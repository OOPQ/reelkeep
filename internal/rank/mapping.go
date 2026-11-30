package rank

import (
	"strconv"
	"strings"

	"github.com/OOPQ/reelkeep/internal/identity"
	"github.com/OOPQ/reelkeep/internal/model"
)

// EntryRow 把榜单条目转成可入库行，统一保留封面/页面地址/引擎/来源。
func EntryRow(e model.RankEntry, engine string) (model.Row, bool) {
	provider, native, ok := identity.ParseToken(e.Token)
	if !ok {
		return model.Row{}, false
	}
	engine = strings.TrimSpace(engine)
	if engine == "" {
		engine = "ytdlp"
	}
	downloadKind := "ytdlp"
	origin := "provider"
	if engine == "native" || engine == "rule" {
		downloadKind = ""
		origin = "imported"
	}
	return model.Row{
		Token: e.Token, UID: e.UID, Status: "new", Engine: engine, Origin: origin,
		Source: provider, SourceID: native, Site: identity.Label(provider),
		Title: e.Title, URL: e.PageURL, PageURL: e.PageURL, CoverURL: e.CoverURL,
		DownloadKind: downloadKind, Rank: strconv.Itoa(e.Rank), Extra: e.Extra,
	}, true
}
