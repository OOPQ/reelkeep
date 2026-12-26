package store

// SetMediaPath 只更新条目的实际文件位置/名称/大小/时间。
// 用于文件布局迁移：不碰状态、标题、分类、评分、播放记录和入库时间。
func (s *Store) SetMediaPath(token, name, path, size, date string) error {
	token = s.ResolveToken(token)
	_, err := s.db.Exec(`UPDATE items SET file_name=?, file_path=?, file_size=?, file_date=? WHERE token=?`,
		name, path, size, date, token)
	return err
}

// RewriteMediaJobPaths 把带路径的压缩任务记录里的旧绝对路径改成新位置。
// 只改 input_path / output_path（指向媒体库成品的字段）；备份、暂存、导出路径不参与。
func (s *Store) RewriteMediaJobPaths(renames map[string]string) error {
	if len(renames) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	for oldPath, newPath := range renames {
		if oldPath == "" || newPath == "" || oldPath == newPath {
			continue
		}
		for _, col := range []string{"input_path", "output_path"} {
			if _, err := tx.Exec(`UPDATE media_jobs SET `+col+`=? WHERE `+col+`=?`, newPath, oldPath); err != nil {
				_ = tx.Rollback()
				return err
			}
		}
	}
	return tx.Commit()
}
