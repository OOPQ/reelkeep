package store

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/model"
)

// Tags 返回全部标签及有效条目数。
func (s *Store) Tags() ([]model.Collection, error) {
	rows, err := s.db.Query(`SELECT t.id, COALESCE(t.name,''), COALESCE(t.color,''),
		COALESCE(t.created_at,''), COALESCE(t.updated_at,''),
		(SELECT COUNT(DISTINCT i.token) FROM item_tags it
			JOIN items i ON i.uid = it.item_uid OR i.token = it.token
			WHERE it.tag_id = t.id AND i.status <> 'recycled'),
		COALESCE((SELECT MAX(it.added_at) FROM item_tags it WHERE it.tag_id = t.id), '')
		FROM tags t ORDER BY t.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Collection
	for rows.Next() {
		var c model.Collection
		if err := rows.Scan(&c.ID, &c.Name, &c.Color, &c.CreatedAt, &c.UpdatedAt, &c.Count, &c.LastUsedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// TagsForToken 返回某条数据所属标签 id 集合。
func (s *Store) TagsForToken(token string) (map[int64]bool, error) {
	token = s.ResolveToken(token)
	rows, err := s.db.Query("SELECT tag_id FROM item_tags WHERE token = ? OR item_uid = (SELECT uid FROM items WHERE token = ?)", token, token)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err == nil {
			out[id] = true
		}
	}
	return out, rows.Err()
}

// TagTokens 返回标签内的 token。
func (s *Store) TagTokens(id int64) ([]string, error) {
	rows, err := s.db.Query(`SELECT COALESCE(NULLIF((SELECT token FROM items WHERE uid = it.item_uid), ''), it.token)
		FROM item_tags it WHERE it.tag_id = ? ORDER BY it.added_at DESC, it.rowid DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err == nil {
			out = append(out, t)
		}
	}
	return out, rows.Err()
}

func (s *Store) CreateTag(name, color string) (int64, error) {
	now := time.Now().Format("2006-01-02 15:04:05")
	res, err := s.db.Exec("INSERT INTO tags (name, color, created_at, updated_at) VALUES (?,?,?,?)",
		name, color, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateTag(id int64, name, color string) error {
	now := time.Now().Format("2006-01-02 15:04:05")
	if name != "" {
		if _, err := s.db.Exec("UPDATE tags SET name = ?, updated_at = ? WHERE id = ?", name, now, id); err != nil {
			return err
		}
	}
	if color != "" {
		if _, err := s.db.Exec("UPDATE tags SET color = ?, updated_at = ? WHERE id = ?", color, now, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) DeleteTag(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM item_tags WHERE tag_id = ?", id); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM tags WHERE id = ?", id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) AddToTag(id int64, tokens []string) error {
	tokens = s.ResolveTokens(tokens)
	now := time.Now().Format("2006-01-02 15:04:05")
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, t := range tokens {
		if _, err := tx.Exec("INSERT INTO item_tags (tag_id, token, item_uid, added_at) VALUES (?,?,COALESCE((SELECT uid FROM items WHERE token = ?),''),?) ON CONFLICT DO NOTHING", id, t, t, now); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("UPDATE tags SET updated_at = ? WHERE id = ?", now, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) RemoveFromTag(id int64, tokens []string) error {
	tokens = s.ResolveTokens(tokens)
	now := time.Now().Format("2006-01-02 15:04:05")
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, t := range tokens {
		if _, err := tx.Exec("DELETE FROM item_tags WHERE tag_id = ? AND (token = ? OR item_uid = (SELECT uid FROM items WHERE token = ?))", id, t, t); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("UPDATE tags SET updated_at = ? WHERE id = ?", now, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) MergeTag(source, target int64) error {
	now := time.Now().Format("2006-01-02 15:04:05")
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT OR IGNORE INTO item_tags(tag_id, token, item_uid, added_at)
		SELECT ?, token, item_uid, added_at FROM item_tags WHERE tag_id = ?`, target, source); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM item_tags WHERE tag_id = ?", source); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM tags WHERE id = ?", source); err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE tags SET updated_at = ? WHERE id = ?", now, target); err != nil {
		return err
	}
	return tx.Commit()
}

// EnsureTag 按名称取回已有标签，不存在时创建，并把 tokens 加入标签。
// 返回 existing 表示复用了已有标签（名称比较不区分大小写和首尾空格）。
func (s *Store) EnsureTag(name, color string, tokens []string) (int64, bool, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0, false, fmt.Errorf("标签名不能为空")
	}
	tokens = s.ResolveTokens(tokens)
	now := time.Now().Format("2006-01-02 15:04:05")
	tx, err := s.db.Begin()
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback()

	var id int64
	existing := false
	if err := tx.QueryRow("SELECT id FROM tags WHERE name = ? COLLATE NOCASE LIMIT 1", name).Scan(&id); err == nil {
		existing = true
	} else if err != sql.ErrNoRows {
		return 0, false, err
	}
	if !existing {
		res, err := tx.Exec("INSERT INTO tags (name, color, created_at, updated_at) VALUES (?,?,?,?)",
			name, color, now, now)
		if err != nil {
			// 并发创建同名标签时回查已有项，而不是把唯一索引错误抛给用户。
			if lookupErr := tx.QueryRow("SELECT id FROM tags WHERE name = ? COLLATE NOCASE LIMIT 1", name).Scan(&id); lookupErr != nil {
				return 0, false, err
			}
			existing = true
		} else if id, err = res.LastInsertId(); err != nil {
			return 0, false, err
		}
	}
	for _, token := range tokens {
		if _, err := tx.Exec(
			"INSERT INTO item_tags (tag_id, token, item_uid, added_at) "+
				"VALUES (?,?,COALESCE((SELECT uid FROM items WHERE token = ?),''),?) "+
				"ON CONFLICT DO NOTHING", id, token, token, now); err != nil {
			return 0, false, err
		}
	}
	if _, err := tx.Exec("UPDATE tags SET updated_at = ? WHERE id = ?", now, id); err != nil {
		return 0, false, err
	}
	if err := tx.Commit(); err != nil {
		return 0, false, err
	}
	return id, existing, nil
}

var _ = sql.ErrNoRows
