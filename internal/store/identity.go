package store

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// ensureIdentitySchema 建立 token 别名表和 deleted_tokens.uid。
// 不新增 provider/native_id 列：source/source_id 直接承担这两个语义。
func (s *Store) ensureIdentitySchema() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS token_aliases (
		old_token     TEXT PRIMARY KEY,
		old_token_key TEXT NOT NULL,
		new_token     TEXT NOT NULL,
		provider      TEXT DEFAULT '',
		native_id     TEXT DEFAULT '',
		created_at    TEXT NOT NULL
	)`); err != nil {
		return err
	}
	if _, err := s.db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_token_aliases_key ON token_aliases(old_token_key)`); err != nil {
		return err
	}
	if _, err := s.db.Exec(`CREATE INDEX IF NOT EXISTS idx_token_aliases_new ON token_aliases(new_token)`); err != nil {
		return err
	}
	has, err := s.hasColumn("deleted_tokens", "uid")
	if err != nil {
		return err
	}
	if !has {
		if _, err := s.db.Exec(`ALTER TABLE deleted_tokens ADD COLUMN uid TEXT DEFAULT ''`); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) hasColumn(table, column string) (bool, error) {
	rows, err := s.db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var dflt sql.NullString
		if rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk) == nil && name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

// backfillDeletedUIDs 给旧删除记录补 uid；已有值不覆盖。
func (s *Store) backfillDeletedUIDs() error {
	_, err := s.db.Exec(`UPDATE deleted_tokens
		SET uid = COALESCE((SELECT uid FROM items WHERE items.token = deleted_tokens.token), '')
		WHERE COALESCE(uid, '') = ''`)
	return err
}

// EnsureTokenAlias 记录旧 token 到新 token 的映射。old==new 时忽略。
// 写入时会折叠已有链（A->B 之后再写 B->C，会把 A 直接改成 C）。
func (s *Store) EnsureTokenAlias(oldToken, newToken, provider, nativeID string) error {
	oldToken = s.ResolveToken(strings.TrimSpace(oldToken))
	newToken = s.ResolveToken(strings.TrimSpace(newToken))
	if oldToken == "" || newToken == "" || oldToken == newToken {
		return nil
	}
	if _, err := s.db.Exec(`UPDATE token_aliases SET new_token=? WHERE new_token=?`, newToken, oldToken); err != nil {
		return err
	}
	_, err := s.db.Exec(`INSERT INTO token_aliases(old_token, old_token_key, new_token, provider, native_id, created_at)
		VALUES (?,?,?,?,?,?)
		ON CONFLICT(old_token) DO UPDATE SET
			old_token_key=excluded.old_token_key,
			new_token=excluded.new_token,
			provider=excluded.provider,
			native_id=excluded.native_id`,
		oldToken, strings.ToLower(oldToken), newToken, provider, nativeID, time.Now().Format("2006-01-02 15:04:05"))
	return err
}

// ResolveToken 把旧 token 解析成当前规范 token；没有别名时原样返回。
// 支持多跳别名（A->B, B->C => A->C），最多 8 跳并检测环。
func (s *Store) ResolveToken(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	cur := raw
	seen := map[string]bool{cur: true}
	for i := 0; i < 8; i++ {
		var next string
		err := s.db.QueryRow(`SELECT new_token FROM token_aliases
			WHERE old_token = ? OR old_token_key = ? LIMIT 1`, cur, strings.ToLower(cur)).Scan(&next)
		next = strings.TrimSpace(next)
		if err != nil || next == "" {
			break
		}
		if seen[next] {
			break // 坏数据成环：停在当前 token，避免死循环
		}
		seen[next] = true
		cur = next
	}
	return cur
}

// ResolveTokens 批量解析并去重，保持原顺序。
func (s *Store) ResolveTokens(tokens []string) []string {
	out := make([]string, 0, len(tokens))
	seen := make(map[string]bool, len(tokens))
	for _, t := range tokens {
		t = s.ResolveToken(t)
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}

// AliasCount 返回已记录别名数量（迁移报告/健康检查用）。
func (s *Store) AliasCount() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM token_aliases`).Scan(&n)
	return n, err
}

// AliasTableReady 供迁移命令判断表是否存在。
func (s *Store) AliasTableReady() bool {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM token_aliases`).Scan(&n)
	return err == nil
}

// ValidateAlias 检查一条别名不会覆盖成环（A->B 且 B->A）。
func (s *Store) ValidateAlias(oldToken, newToken string) error {
	if oldToken == newToken {
		return nil
	}
	var back string
	err := s.db.QueryRow(`SELECT new_token FROM token_aliases WHERE old_token = ? OR old_token_key = ? LIMIT 1`,
		newToken, strings.ToLower(newToken)).Scan(&back)
	if err == nil && strings.EqualFold(strings.TrimSpace(back), oldToken) {
		return fmt.Errorf("token 别名成环: %s <-> %s", oldToken, newToken)
	}
	return nil
}
