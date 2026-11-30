// Package migrate 提供 Reelkeep 数据迁移工具。
//
// token-v2 把旧 token（ytdlp@id、裸 id、source@id）统一成 provider@nativeID，
// 同时保留 token_aliases 和已有 uid，确保文件绑定/合集/标签/下载任务不断。
package migrate

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/OOPQ/reelkeep/internal/identity"
	"github.com/OOPQ/reelkeep/internal/store"
)

// Change 是一条 token 迁移计划。
type Change struct {
	OldToken string `json:"oldToken"`
	NewToken string `json:"newToken"`
	Provider string `json:"provider"`
	NativeID string `json:"nativeId"`
	Source   string `json:"source"`
	SourceID string `json:"sourceId"`
	Title    string `json:"title,omitempty"`
	UID      string `json:"uid,omitempty"`
}

// Plan 是一次迁移的完整计划。
type Plan struct {
	Changes   []Change `json:"changes"`
	Conflicts []string `json:"conflicts,omitempty"`
	Skipped   int      `json:"skipped"`
}

// Result 是 apply 的结果。
type Result struct {
	Migrated int `json:"migrated"`
	Aliases  int `json:"aliases"`
}

// BuildPlan 扫描 items，推导 provider/nativeID，生成待迁移列表。
func BuildPlan(st *store.Store) (*Plan, error) {
	rows, err := st.DB().Query(`SELECT COALESCE(token,''), COALESCE(source,''), COALESCE(source_id,''),
		COALESCE(site,''), COALESCE(extra,''), COALESCE(uid,''), COALESCE(title,'') FROM items`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type item struct {
		token, source, sourceID, site, extra, uid, title string
	}
	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.token, &it.source, &it.sourceID, &it.site, &it.extra, &it.uid, &it.title); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// MaxOpenConns(1)：必须先释放 items 查询，才能开下一个查询。
	_ = rows.Close()

	existing := make(map[string]bool, len(items))
	for _, it := range items {
		existing[it.token] = true
	}
	planned := make(map[string]bool, len(items))
	plan := &Plan{}
	for _, it := range items {
		provider, nativeID := deriveIdentity(it.token, it.source, it.sourceID, it.site, it.extra)
		newToken := identity.Token(provider, nativeID)
		if newToken == "" || newToken == provider {
			plan.Skipped++
			continue
		}
		if newToken == it.token && strings.EqualFold(provider, it.source) && nativeID == it.sourceID {
			plan.Skipped++
			continue
		}
		if existing[newToken] && newToken != it.token {
			plan.Conflicts = append(plan.Conflicts, fmt.Sprintf("%s -> %s（目标 token 已存在）", it.token, newToken))
			continue
		}
		if planned[newToken] {
			plan.Conflicts = append(plan.Conflicts, fmt.Sprintf("%s -> %s（计划内重复）", it.token, newToken))
			continue
		}
		planned[newToken] = true
		plan.Changes = append(plan.Changes, Change{
			OldToken: it.token, NewToken: newToken, Provider: provider, NativeID: nativeID,
			Source: provider, SourceID: nativeID, Title: it.title, UID: it.uid,
		})
	}

	// 已彻底删除的条目不在 items 里，但 deleted_tokens 仍要能响应旧 token，
	// 否则用户重新粘贴旧链接时可能绕过删除记录。
	seenOld := make(map[string]bool, len(plan.Changes))
	for _, c := range plan.Changes {
		seenOld[c.OldToken] = true
	}
	rows2, err := st.DB().Query(`SELECT COALESCE(token,''), COALESCE(source,''), COALESCE(title,''), COALESCE(uid,'')
		FROM deleted_tokens`)
	if err != nil {
		return nil, err
	}
	defer rows2.Close()
	for rows2.Next() {
		var token, source, title, uid string
		if err := rows2.Scan(&token, &source, &title, &uid); err != nil {
			return nil, err
		}
		if token == "" || seenOld[token] {
			continue
		}
		provider, nativeID := deriveIdentity(token, source, "", "", "")
		newToken := identity.Token(provider, nativeID)
		if newToken == "" || newToken == token {
			continue
		}
		if existing[newToken] {
			plan.Conflicts = append(plan.Conflicts, fmt.Sprintf("%s -> %s（删除记录目标 token 已存在）", token, newToken))
			continue
		}
		seenOld[token] = true
		plan.Changes = append(plan.Changes, Change{
			OldToken: token, NewToken: newToken, Provider: provider, NativeID: nativeID,
			Source: provider, SourceID: nativeID, Title: title, UID: uid,
		})
	}
	return plan, rows2.Err()
}

// Apply 在单个事务里执行迁移。执行前调用方应自行备份数据库。
func Apply(ctx context.Context, st *store.Store, plan *Plan) (Result, error) {
	var res Result
	if plan == nil || len(plan.Changes) == 0 {
		return res, nil
	}
	tx, err := st.DB().BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer tx.Rollback()

	for _, c := range plan.Changes {
		if err := applyOne(ctx, tx, c); err != nil {
			return res, fmt.Errorf("%s -> %s: %w", c.OldToken, c.NewToken, err)
		}
		res.Migrated++
		if c.OldToken != c.NewToken {
			res.Aliases++
		}
	}
	if err := tx.Commit(); err != nil {
		return res, err
	}
	return res, nil
}

func applyOne(ctx context.Context, tx *sql.Tx, c Change) error {
	// token 没变但 source/site 需要归一（例如旧 web -> other 再回到 web）：
	// 只更新元数据，绝不能走下面的关系表 DELETE，否则会把合集/标签清空。
	if c.OldToken == c.NewToken {
		if _, err := tx.ExecContext(ctx, `UPDATE items SET source=?, source_id=?, site=? WHERE token=?`,
			c.Provider, c.NativeID, identity.Label(c.Provider), c.OldToken); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE deleted_tokens SET source=? WHERE token=?`, c.Provider, c.OldToken)
		return err
	}

	// 1) 记录别名。旧 token 和 lower-case 旧 token 都能解析。
	if c.OldToken != c.NewToken {
		// 折叠已有链：A->B 之后再写 B->C，A 直接指向 C。
		if _, err := tx.ExecContext(ctx, `UPDATE token_aliases SET new_token=? WHERE new_token=?`, c.NewToken, c.OldToken); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO token_aliases(old_token, old_token_key, new_token, provider, native_id, created_at)
			VALUES (?,?,?,?,?,datetime('now'))
			ON CONFLICT(old_token) DO UPDATE SET
				old_token_key=excluded.old_token_key, new_token=excluded.new_token,
				provider=excluded.provider, native_id=excluded.native_id`,
			c.OldToken, strings.ToLower(c.OldToken), c.NewToken, c.Provider, c.NativeID); err != nil {
			return err
		}
	}

	// 2) items：只改 token/source/source_id/site，uid 保持原值。
	if _, err := tx.ExecContext(ctx, `UPDATE items SET token=?, source=?, source_id=?, site=? WHERE token=?`,
		c.NewToken, c.Provider, c.NativeID, identity.Label(c.Provider), c.OldToken); err != nil {
		return err
	}

	// 3) 关系表：先原地改 token，再清理可能残留的旧行。
	// 不能 INSERT 新行再删旧行：collection_items/item_tags 有 (collection_id,item_uid)
	// 唯一索引，新行会和旧行冲突并被 IGNORE 掉。
	for _, stmt := range []string{
		`UPDATE OR IGNORE collection_items SET token=? WHERE token=?`,
		`DELETE FROM collection_items WHERE token=?`,
		`UPDATE OR IGNORE item_tags SET token=? WHERE token=?`,
		`DELETE FROM item_tags WHERE token=?`,
	} {
		args := []any{c.NewToken, c.OldToken}
		if strings.HasPrefix(strings.TrimSpace(stmt), "DELETE") {
			args = []any{c.OldToken}
		}
		if _, err := tx.ExecContext(ctx, stmt, args...); err != nil {
			return err
		}
	}

	// 4) 下载任务同时更新 source/source_id，避免 token 变了但来源还是 ytdlp。
	if err := renameDownloadTask(ctx, tx, c); err != nil {
		return err
	}
	if err := renameSingleToken(ctx, tx, "cover_tasks", c.OldToken, c.NewToken); err != nil {
		return err
	}
	if err := renameSingleToken(ctx, tx, "deleted_tokens", c.OldToken, c.NewToken); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE deleted_tokens SET source=? WHERE token=?`, c.Provider, c.NewToken); err != nil {
		return err
	}

	// 5) 非主键/弱关联表直接替换。
	for _, stmt := range []string{
		`UPDATE collections SET cover_token=? WHERE cover_token=?`,
		`UPDATE audit_log SET token=? WHERE token=?`,
		`UPDATE torrent_job_files SET media_token=? WHERE media_token=?`,
	} {
		if _, err := tx.ExecContext(ctx, stmt, c.NewToken, c.OldToken); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE inbox_items SET token=?, dedupe_key='t:'||lower(?) WHERE token=?`, c.NewToken, c.NewToken, c.OldToken); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE inbox_items SET source=? WHERE token=?`, c.Provider, c.NewToken); err != nil {
		return err
	}
	return nil
}

func renameDownloadTask(ctx context.Context, tx *sql.Tx, c Change) error {
	var n int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM download_tasks WHERE token=?", c.NewToken).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		if _, err := tx.ExecContext(ctx, "DELETE FROM download_tasks WHERE token=?", c.OldToken); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "UPDATE download_tasks SET source=?, source_id=? WHERE token=?", c.Provider, c.NativeID, c.NewToken)
		return err
	}
	_, err := tx.ExecContext(ctx, "UPDATE download_tasks SET token=?, source=?, source_id=? WHERE token=?", c.NewToken, c.Provider, c.NativeID, c.OldToken)
	return err
}

func renameSingleToken(ctx context.Context, tx *sql.Tx, table, oldToken, newToken string) error {
	var n int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table+" WHERE token=?", newToken).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		// 目标已存在：删除旧行，避免主键冲突；旧任务内容已由目标行/UID 关联覆盖。
		_, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE token=?", oldToken)
		return err
	}
	_, err := tx.ExecContext(ctx, "UPDATE "+table+" SET token=? WHERE token=?", newToken, oldToken)
	return err
}

func deriveIdentity(token, source, sourceID, site, extra string) (provider, nativeID string) {
	token = strings.TrimSpace(token)
	source = strings.TrimSpace(source)
	sourceID = strings.TrimSpace(sourceID)
	nativeID = sourceID
	parsedWeb := false
	if p, id, ok := identity.ParseToken(token); ok {
		if nativeID == "" {
			nativeID = id
		}
		parsedWeb = p == "web"
		// web/other 保留，其余优先用 token 前缀。
		if p != "web" && p != "other" && p != "ytdlp" {
			provider = p
		}
	} else if nativeID == "" {
		nativeID = token
	}
	if nativeID == "" {
		nativeID = token
	}

	legacyWeb := parsedWeb || source == "web" || source == "other"
	if provider == "" && !legacyWeb {
		extractorKey, extractor := extractorFromExtra(extra)
		if p := identity.ProviderFromValues(extractorKey, extractor, site); p != "web" {
			provider = p
		}
	}
	if provider == "" && !legacyWeb && source != "" && source != "ytdlp" && source != "other" {
		provider = identity.NormalizeProvider(source)
	}
	if provider == "" {
		provider = "web"
	}
	return provider, nativeID
}

func extractorFromExtra(extra string) (key, name string) {
	if strings.TrimSpace(extra) == "" {
		return "", ""
	}
	var m map[string]any
	if json.Unmarshal([]byte(extra), &m) != nil {
		return "", ""
	}
	get := func(k string) string {
		if v, ok := m[k].(string); ok {
			return v
		}
		return ""
	}
	return get("extractorKey"), get("extractor")
}
