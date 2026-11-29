package store

import (
	"time"
)

func (s *Store) ensurePlatformSchema() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS platform_installs (
  platform_id TEXT PRIMARY KEY,
  installed_at TEXT NOT NULL DEFAULT ''
)`)
	return err
}

func (s *Store) InstallPlatform(id string) error {
	_, err := s.db.Exec(`INSERT INTO platform_installs(platform_id, installed_at) VALUES(?,?)
		ON CONFLICT(platform_id) DO NOTHING`, id, time.Now().Format("2006-01-02 15:04:05"))
	return err
}

func (s *Store) IsPlatformInstalled(id string) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM platform_installs WHERE platform_id=?`, id).Scan(&n)
	return n > 0, err
}

func (s *Store) ListPlatformInstalls() (map[string]bool, error) {
	rows, err := s.db.Query(`SELECT platform_id FROM platform_installs`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func (s *Store) UninstallPlatform(id string) error {
	_, err := s.db.Exec(`DELETE FROM platform_installs WHERE platform_id=?`, id)
	return err
}
