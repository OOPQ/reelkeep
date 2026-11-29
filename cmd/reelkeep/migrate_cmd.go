package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/config"
	"github.com/OOPQ/reelkeep/internal/migrate"
	"github.com/OOPQ/reelkeep/internal/store"
)

func runMigrateCommand(args []string) int {
	if len(args) == 0 || args[0] != "token-v2" {
		fmt.Fprint(os.Stderr, `用法:
  reelkeep migrate token-v2 --project <项目目录> [--apply] [--rollback] [--json]

默认只做 dry-run（在数据库副本上计算，不改原库）。
--apply 会先复制一份 pre-token-v2 备份，再执行迁移。
--rollback 恢复最近一次 pre-token-v2 备份，并反向改名缓存文件。
`)
		return 2
	}
	fs := flag.NewFlagSet("migrate token-v2", flag.ContinueOnError)
	project := fs.String("project", "", "项目目录（必填）")
	apply := fs.Bool("apply", false, "执行迁移；缺省只 dry-run")
	rollback := fs.Bool("rollback", false, "回滚最近一次迁移")
	asJSON := fs.Bool("json", false, "输出 JSON")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if strings.TrimSpace(*project) == "" {
		fmt.Fprintln(os.Stderr, "必须用 --project 指定项目目录；不要对默认/最近项目做迁移")
		return 2
	}
	if *rollback && *apply {
		fmt.Fprintln(os.Stderr, "--apply 与 --rollback 不能同时使用")
		return 2
	}
	root, err := config.Resolve(*project)
	if err != nil {
		fmt.Fprintln(os.Stderr, "项目路径无效:", err)
		return 1
	}
	paths := config.ForRoot(root)
	if err := paths.Ensure(); err != nil {
		fmt.Fprintln(os.Stderr, "初始化项目失败:", err)
		return 1
	}
	if *rollback {
		return rollbackTokenV2(paths)
	}

	var st *store.Store
	var cleanup func()
	backupPath := ""
	if *apply {
		backupPath, err = backupDBFiles(paths.DataDir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "备份数据库失败:", err)
			return 1
		}
		fmt.Fprintln(os.Stderr, "已备份数据库:", backupPath)
		st, err = store.Open(paths.Database)
		if err != nil {
			fmt.Fprintln(os.Stderr, "打开数据库失败:", err)
			return 1
		}
		cleanup = func() { _ = st.Close() }
	} else {
		st, cleanup, err = openDBCopy(paths.Database)
		if err != nil {
			fmt.Fprintln(os.Stderr, "准备 dry-run 数据库副本失败:", err)
			return 1
		}
	}
	defer cleanup()

	plan, err := migrate.BuildPlan(st)
	if err != nil {
		fmt.Fprintln(os.Stderr, "生成迁移计划失败:", err)
		return 1
	}
	if *asJSON {
		out := map[string]any{"ok": true, "dryRun": !*apply, "plan": plan}
		if *apply {
			res, err := migrate.Apply(context.Background(), st, plan)
			if err != nil {
				out["ok"], out["error"] = false, err.Error()
				_ = json.NewEncoder(os.Stdout).Encode(out)
				return 1
			}
			renamed, pairs, ferrs := migrate.RenameTokenFiles(plan, []string{paths.Covers, paths.Thumbs}, paths.Snapshots)
			if backupPath != "" {
				writeCacheManifest(backupPath, pairs)
			}
			out["result"] = res
			out["cacheRenamed"], out["cacheErrors"] = renamed, ferrs
			if n, lerr := migrate.WriteLedger(paths.LedgerCSV, st); lerr != nil {
				out["ledgerError"] = lerr.Error()
			} else {
				out["ledgerRows"] = n
			}
		}
		_ = json.NewEncoder(os.Stdout).Encode(out)
		return 0
	}

	fmt.Printf("待迁移: %d 条，跳过: %d 条，冲突: %d 条\n", len(plan.Changes), plan.Skipped, len(plan.Conflicts))
	for i, c := range plan.Changes {
		if i >= 30 {
			fmt.Printf("... 还有 %d 条\n", len(plan.Changes)-i)
			break
		}
		fmt.Printf("  %s -> %s\n", c.OldToken, c.NewToken)
	}
	for _, c := range plan.Conflicts {
		fmt.Println("冲突:", c)
	}
	if len(plan.Conflicts) > 0 {
		fmt.Fprintln(os.Stderr, "存在冲突，未执行迁移；先手动处理冲突条目")
		return 1
	}
	if !*apply {
		fmt.Println("dry-run 完成，原数据库未修改。确认后加 --apply 执行。")
		return 0
	}
	res, err := migrate.Apply(context.Background(), st, plan)
	if err != nil {
		fmt.Fprintln(os.Stderr, "迁移失败（事务已回滚）:", err)
		return 1
	}
	renamed, pairs, ferrs := migrate.RenameTokenFiles(plan, []string{paths.Covers, paths.Thumbs}, paths.Snapshots)
	for _, e := range ferrs {
		fmt.Fprintln(os.Stderr, "缓存文件迁移警告:", e)
	}
	if backupPath != "" {
		writeCacheManifest(backupPath, pairs)
	}
	ledgerRows, lerr := migrate.WriteLedger(paths.LedgerCSV, st)
	if lerr != nil {
		fmt.Fprintln(os.Stderr, "重写 ledger.csv 失败:", lerr)
	}
	fmt.Printf("迁移完成: %d 条，写入别名 %d 条，缓存文件 %d 个，ledger %d 行\n",
		res.Migrated, res.Aliases, renamed, ledgerRows)
	return 0
}

// backupDBFiles 在打开数据库前复制 data.db/WAL/SHM，避免 schema/UID 回填先改原库。
func backupDBFiles(dataDir string) (string, error) {
	dir := filepath.Join(dataDir, "backups")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := "pre-token-v2-" + time.Now().Format("20060102-150405")
	dst := filepath.Join(dir, name)
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return "", err
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		src := filepath.Join(dataDir, "data.db"+suffix)
		if _, err := os.Stat(src); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return "", err
		}
		if err := copyFile(src, filepath.Join(dst, "data.db"+suffix)); err != nil {
			return "", err
		}
	}
	if src := filepath.Join(dataDir, "ledger.csv"); fileExists(src) {
		if err := copyFile(src, filepath.Join(dst, "ledger.csv")); err != nil {
			return "", err
		}
	}
	return dst, nil
}

func writeCacheManifest(backupDir string, pairs []migrate.FileRename) {
	if backupDir == "" {
		return
	}
	b, err := json.MarshalIndent(pairs, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(backupDir, "cache-renames.json"), b, 0o644)
}

func rollbackTokenV2(paths config.Paths) int {
	backupDir, err := findLatestBackup(paths.DataDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "找不到 pre-token-v2 备份:", err)
		return 1
	}
	if b, err := os.ReadFile(filepath.Join(backupDir, "cache-renames.json")); err == nil {
		var pairs []migrate.FileRename
		if json.Unmarshal(b, &pairs) == nil {
			restored, ferrs := migrate.RollbackFileRenames(pairs)
			for _, e := range ferrs {
				fmt.Fprintln(os.Stderr, "缓存文件回滚警告:", e)
			}
			fmt.Printf("缓存文件回滚: %d 个\n", restored)
		}
	}
	// 先删除当前 WAL/SHM，避免旧 WAL 覆盖恢复后的主库。
	for _, suffix := range []string{"-wal", "-shm"} {
		_ = os.Remove(filepath.Join(paths.DataDir, "data.db"+suffix))
	}
	for _, name := range []string{"data.db", "data.db-wal", "data.db-shm", "ledger.csv"} {
		src := filepath.Join(backupDir, name)
		if !fileExists(src) {
			continue
		}
		if err := copyFile(src, filepath.Join(paths.DataDir, name)); err != nil {
			fmt.Fprintf(os.Stderr, "恢复 %s 失败: %v\n", name, err)
			return 1
		}
	}
	fmt.Println("已回滚最近一次 token-v2 迁移:", backupDir)
	fmt.Println("请确认 Reelkeep 已关闭后再重新打开项目。")
	return 0
}

func findLatestBackup(dataDir string) (string, error) {
	dir := filepath.Join(dataDir, "backups")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), "pre-token-v2-") {
			names = append(names, e.Name())
		}
	}
	if len(names) == 0 {
		return "", fmt.Errorf("没有 pre-token-v2-* 备份")
	}
	sort.Strings(names)
	return filepath.Join(dir, names[len(names)-1]), nil
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func openDBCopy(dbPath string) (*store.Store, func(), error) {
	// 不用系统 TEMP：受控环境/低权限进程经常不可写。副本放在项目 data 目录下。
	dir, err := os.MkdirTemp(filepath.Dir(dbPath), "token-v2-dry-*")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	for _, suffix := range []string{"", "-wal", "-shm"} {
		src := dbPath + suffix
		if _, err := os.Stat(src); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			cleanup()
			return nil, nil, err
		}
		if err := copyFile(src, filepath.Join(dir, "data.db"+suffix)); err != nil {
			cleanup()
			return nil, nil, err
		}
	}
	st, err := store.Open(filepath.Join(dir, "data.db"))
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return st, func() { _ = st.Close(); cleanup() }, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
