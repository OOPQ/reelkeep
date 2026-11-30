package rank

import (
	"errors"
	"fmt"
	"strings"

	"github.com/OOPQ/reelkeep/internal/model"
	"github.com/OOPQ/reelkeep/internal/source"
)

// SyncListSources 把注册表里的所有源统一同步成榜单：
//   - 有 listUrl 的源生成 yt-dlp 列表榜单；
//   - 有 ranks 的源生成 source 榜单（内置/导入、声明式/原生一致）。
func (s *Service) SyncListSources(sources []source.ListSourceInfo) error {
	var errs []error
	for _, ls := range sources {
		key := strings.TrimSpace(ls.Key)
		if key == "" || ls.Deprecated {
			continue
		}
		if url := strings.TrimSpace(ls.ListURL); url != "" {
			if err := s.EnsureCharts([]model.RankChart{
				ChartFromListSource(key, ls.Name, ls.Provider, url),
			}); err != nil {
				errs = append(errs, fmt.Errorf("%s listUrl: %w", key, err))
			}
		}
		if len(ls.Ranks) > 0 {
			if err := s.SyncSourceCharts(key, ls.Name, ls.Provider, ls.Ranks); err != nil {
				errs = append(errs, fmt.Errorf("%s ranks: %w", key, err))
			}
		}
	}
	return errors.Join(errs...)
}

// SyncSourceCharts 把内置解析器的 ranks 同步为当前项目榜单：
//   - 新 rank 默认启用但不会自动抓取；
//   - 已有 rank 保留启用/删除状态；
//   - 已删除的 rank 隐藏但保留快照。
//
// 删除过的榜单不会被下一次启动重新恢复；需要恢复时从榜单目录重新添加。
func (s *Service) SyncSourceCharts(sourceID, name, provider string, ranks []source.Rank) error {
	if strings.TrimSpace(sourceID) == "" {
		return fmt.Errorf("source id 为空")
	}
	if provider == "" {
		provider = sourceID
	}
	charts := make([]model.RankChart, 0, len(ranks))
	keys := make([]string, 0, len(ranks))
	for _, rk := range ranks {
		key := strings.TrimSpace(rk.Key)
		if key == "" {
			continue
		}
		label := strings.TrimSpace(rk.Label)
		if label == "" {
			label = key
		}
		keys = append(keys, key)
		charts = append(charts, model.RankChart{
			ID: "src-" + sourceID + "-" + key, Name: name + " · " + label,
			Provider: provider, Engine: "rule", Kind: "latest",
			SourceID: sourceID, ChartKey: key, Origin: "source", Enabled: true,
		})
	}
	if len(charts) > 0 {
		if err := s.EnsureCharts(charts); err != nil {
			return err
		}
	}
	if err := s.st.HideSourceChartsExcept(sourceID, keys); err != nil {
		return err
	}
	return s.st.UnhideSourceCharts(sourceID, keys)
}

func (s *Service) HideSourceCharts(sourceID string) error {
	hidden := true
	return s.st.UpdateSourceCharts(sourceID, nil, &hidden)
}
