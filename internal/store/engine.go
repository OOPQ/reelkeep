package store

import (
	"github.com/OOPQ/reelkeep/internal/identity"
)

func (s *Store) ensureEngineColumns() error {
	for _, c := range []struct{ table, column string }{
		{"items", "engine"}, {"items", "origin"},
		{"download_tasks", "engine"}, {"download_tasks", "origin"},
	} {
		has, err := s.hasColumn(c.table, c.column)
		if err != nil {
			return err
		}
		if has {
			continue
		}
		if _, err := s.db.Exec("ALTER TABLE " + c.table + " ADD COLUMN " + c.column + " TEXT DEFAULT ''"); err != nil {
			return err
		}
	}
	return nil
}

// backfillEngineOrigin 给旧 items 补 engine/origin，不覆盖已有值。
func (s *Store) backfillEngineOrigin() error {
	rows, err := s.db.Query(`SELECT token, COALESCE(source,''), COALESCE(extra,'')
		FROM items WHERE COALESCE(engine,'') = '' OR COALESCE(origin,'') = ''`)
	if err != nil {
		return err
	}
	type item struct{ token, source, extra string }
	var list []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.token, &it.source, &it.extra) == nil {
			list = append(list, it)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	for _, it := range list {
		engine := identity.EngineFor(it.source, it.extra)
		if _, err := s.db.Exec(`UPDATE items SET engine=CASE WHEN COALESCE(engine,'')='' THEN ? ELSE engine END,
			origin=CASE WHEN COALESCE(origin,'')='' THEN ? ELSE origin END WHERE token=?`,
			engine, identity.OriginFor(engine), it.token); err != nil {
			return err
		}
	}
	return nil
}

// backfillTaskEngineOrigin 给旧下载任务补 engine/origin。
func (s *Store) backfillTaskEngineOrigin() error {
	rows, err := s.db.Query(`SELECT token, COALESCE(source,'') FROM download_tasks
		WHERE COALESCE(engine,'') = '' OR COALESCE(origin,'') = ''`)
	if err != nil {
		return err
	}
	type task struct{ token, source string }
	var list []task
	for rows.Next() {
		var t task
		if rows.Scan(&t.token, &t.source) == nil {
			list = append(list, t)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	for _, t := range list {
		engine := identity.EngineFor(t.source, "")
		if _, err := s.db.Exec(`UPDATE download_tasks SET engine=CASE WHEN COALESCE(engine,'')='' THEN ? ELSE engine END,
			origin=CASE WHEN COALESCE(origin,'')='' THEN ? ELSE origin END WHERE token=?`,
			engine, identity.OriginFor(engine), t.token); err != nil {
			return err
		}
	}
	return nil
}
