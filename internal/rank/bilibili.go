package rank

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/OOPQ/reelkeep/internal/identity"
	"github.com/OOPQ/reelkeep/internal/model"
)

const bilibiliRankURL = "https://api.bilibili.com/x/web-interface/ranking/v2?rid=0&type=all"

type BilibiliFetcher struct {
	client *http.Client
}

func NewBilibiliFetcher() *BilibiliFetcher {
	return &BilibiliFetcher{client: &http.Client{Timeout: 30 * time.Second}}
}

func BilibiliCharts() []model.RankChart {
	return []model.RankChart{
		{
			ID: "bilibili-all", Name: "B站全站榜", Provider: "bilibili", Engine: "bilibili",
			Kind: "numeric", Period: "all", URLTemplate: bilibiliRankURL, Enabled: true,
		},
		{
			ID: "bilibili-origin", Name: "B站原创榜", Provider: "bilibili", Engine: "bilibili",
			Kind: "numeric", Period: "origin",
			URLTemplate: "https://api.bilibili.com/x/web-interface/ranking/v2?rid=0&type=origin",
			Enabled:     true,
		},
	}
}

type bilibiliResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		List []struct {
			AID      int64  `json:"aid"`
			BVID     string `json:"bvid"`
			Title    string `json:"title"`
			Pic      string `json:"pic"`
			Duration int    `json:"duration"`
			PubDate  int64  `json:"pubdate"`
			Owner    struct {
				Name string `json:"name"`
			} `json:"owner"`
			Stat struct {
				View int64 `json:"view"`
			} `json:"stat"`
		} `json:"list"`
	} `json:"data"`
}

func (f *BilibiliFetcher) Fetch(ctx context.Context, chart model.RankChart, req Request) ([]model.RankEntry, error) {
	raw := strings.TrimSpace(chart.URLTemplate)
	if raw == "" {
		raw = bilibiliRankURL
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	if req.Period != "" {
		q.Set("type", req.Period)
	}
	u.RawQuery = q.Encode()
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36")
	httpReq.Header.Set("Referer", "https://www.bilibili.com/")
	httpReq.Header.Set("Accept", "application/json, text/plain, */*")
	resp, err := f.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("B站榜单请求失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusPreconditionFailed {
		return nil, fmt.Errorf("B站榜单被风控（HTTP 412）；稍后重试或配置代理")
	}
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("B站榜单 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var body bilibiliResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("B站榜单 JSON 解析失败: %w", err)
	}
	if body.Code != 0 {
		return nil, fmt.Errorf("B站榜单接口错误 %d: %s", body.Code, body.Message)
	}
	out := make([]model.RankEntry, 0, len(body.Data.List))
	for i, item := range body.Data.List {
		bvid := strings.TrimSpace(item.BVID)
		if bvid == "" {
			continue
		}
		cover := strings.TrimSpace(item.Pic)
		if strings.HasPrefix(cover, "//") {
			cover = "https:" + cover
		}
		if strings.HasPrefix(cover, "http://") {
			cover = "https://" + strings.TrimPrefix(cover, "http://")
		}
		extra, _ := json.Marshal(map[string]any{
			"aid": item.AID, "pic": cover, "owner": item.Owner.Name,
			"duration": item.Duration, "pubdate": item.PubDate, "views": item.Stat.View,
		})
		out = append(out, model.RankEntry{
			Rank: i + 1, Token: identity.Token("bilibili", bvid), UID: identity.UID("bilibili", bvid),
			Title: item.Title, PageURL: "https://www.bilibili.com/video/" + bvid,
			CoverURL: cover, Score: float64(item.Stat.View), Extra: string(extra),
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("B站榜单没有条目")
	}
	return out, nil
}
