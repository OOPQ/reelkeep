package store

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// queryer 让迁移代码既能跑在 *sql.DB，也能跑在单个事务里。
type queryer interface {
	Exec(query string, args ...any) (sql.Result, error)
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

type migration struct {
	version int
	name    string
	fn      func(queryer) error
}

// migrations 是数据库 schema 的唯一演进入口。
// 已发布的版本只能追加，不能改写；需要改表时新增一个版本。
var migrations = []migration{
	{version: 1, name: "bootstrap", fn: migrateV1},
	{version: 2, name: "download-quality", fn: migrateV2},
	{version: 3, name: "chart-auto-mode", fn: migrateV3},
}

// CurrentSchemaVersion 返回当前代码支持的最高 schema 版本。
func CurrentSchemaVersion() int {
	if len(migrations) == 0 {
		return 0
	}
	return migrations[len(migrations)-1].version
}

// migrateSchema 按版本顺序执行尚未应用的迁移。
func (s *Store) migrateSchema() error {
	return applyMigrations(s.db, migrations)
}

func applyMigrations(db *sql.DB, list []migration) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version    INTEGER PRIMARY KEY,
		name       TEXT NOT NULL,
		applied_at TEXT NOT NULL
	)`); err != nil {
		return fmt.Errorf("创建 schema_migrations 失败: %w", err)
	}
	var current int
	if err := db.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&current); err != nil {
		return fmt.Errorf("读取 schema 版本失败: %w", err)
	}
	newest := 0
	if len(list) > 0 {
		newest = list[len(list)-1].version
	}
	if current > newest {
		return fmt.Errorf("数据库 schema v%d 高于当前程序支持的 v%d，请升级 Reelkeep", current, newest)
	}
	for _, m := range list {
		if m.version <= current {
			continue
		}
		if m.version != current+1 {
			return fmt.Errorf("迁移版本不连续：当前 v%d，下一条 v%d (%s)", current, m.version, m.name)
		}
		tx, err := db.Begin()
		if err != nil {
			return fmt.Errorf("开始迁移 v%d (%s) 失败: %w", m.version, m.name, err)
		}
		if err := m.fn(tx); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("迁移 v%d (%s) 失败: %w", m.version, m.name, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations(version, name, applied_at) VALUES(?,?,?)`,
			m.version, m.name, time.Now().Format("2006-01-02 15:04:05")); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("记录迁移 v%d (%s) 失败: %w", m.version, m.name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("提交迁移 v%d (%s) 失败: %w", m.version, m.name, err)
		}
		current = m.version
	}
	return nil
}

// migrateV1 是当前 schema 的幂等基线：新库直接建全量，老库补齐历史缺列。
func migrateV1(q queryer) error {
	if err := execScript(q, schema); err != nil {
		return fmt.Errorf("建表失败: %w", err)
	}
	for _, stmt := range ftsTriggers {
		if _, err := q.Exec(stmt); err != nil {
			return fmt.Errorf("建全文索引失败: %w", err)
		}
	}
	if err := ensureLegacyColumns(q); err != nil {
		return err
	}
	if err := ensureUIDColumns(q); err != nil {
		return err
	}
	if err := ensureIdentitySchema(q); err != nil {
		return err
	}
	if err := ensureEngineColumns(q); err != nil {
		return err
	}
	if err := ensureRankSchema(q); err != nil {
		return err
	}
	if err := ensurePlatformSchema(q); err != nil {
		return err
	}
	if err := ensurePreviewPriority(q); err != nil {
		return err
	}
	return nil
}

// ensureLegacyColumns 补齐 2026 年之前老库缺少的列。
func ensureLegacyColumns(q queryer) error {
	for _, c := range []struct{ table, column, decl string }{
		{"collections", "color", "TEXT DEFAULT ''"},
		{"collections", "cover_token", "TEXT DEFAULT ''"},
		{"download_tasks", "files", "TEXT DEFAULT '[]'"},
		{"download_tasks", "name", "TEXT DEFAULT ''"},
		{"items", "file_added_at", "TEXT DEFAULT ''"},
	} {
		has, err := hasColumn(q, c.table, c.column)
		if err != nil {
			return err
		}
		if has {
			continue
		}
		if _, err := q.Exec("ALTER TABLE " + c.table + " ADD COLUMN " + c.column + " " + c.decl); err != nil {
			return err
		}
	}
	return nil
}

// migrateV2 给下载任务补画质列（yt-dlp 引擎用）；旧任务空值表示跟随设置。
func migrateV2(q queryer) error {
	has, err := hasColumn(q, "download_tasks", "quality")
	if err != nil {
		return err
	}
	if has {
		return nil
	}
	if _, err := q.Exec(`ALTER TABLE download_tasks ADD COLUMN quality TEXT DEFAULT ''`); err != nil {
		return fmt.Errorf("添加 download_tasks.quality 失败: %w", err)
	}
	return nil
}

// migrateV3 给榜单增加抓取后自动处理模式；旧榜单默认 off。
func migrateV3(q queryer) error {
	has, err := hasColumn(q, "rank_charts", "auto_mode")
	if err != nil {
		return err
	}
	if has {
		return nil
	}
	if _, err := q.Exec(`ALTER TABLE rank_charts ADD COLUMN auto_mode TEXT NOT NULL DEFAULT 'off'`); err != nil {
		return fmt.Errorf("添加 rank_charts.auto_mode 失败: %w", err)
	}
	return nil
}

func execScript(q queryer, script string) error {
	for _, stmt := range strings.Split(script, ";") {
		if strings.TrimSpace(stmt) == "" {
			continue
		}
		if _, err := q.Exec(stmt); err != nil {
			return fmt.Errorf("执行 %q 失败: %w", firstLine(stmt), err)
		}
	}
	return nil
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 80 {
		s = s[:80]
	}
	return s
}
