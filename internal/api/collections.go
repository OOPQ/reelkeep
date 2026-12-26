package api

import (
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/OOPQ/reelkeep/internal/model"
)

func (s *Server) handleDeleted(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	items := make([]model.DeletedToken, 0, len(s.deleted))
	seen := make(map[string]bool, len(s.deleted))
	for _, d := range s.deleted {
		// s.deleted 同时按 token 和 uid 建索引，同一记录会出现两次。
		key := d.Token
		if key == "" {
			key = d.UID
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		items = append(items, d)
	}
	s.mu.RUnlock()
	sort.Slice(items, func(i, j int) bool { return items[i].DeletedAt > items[j].DeletedAt })
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": len(items), "items": items})
}

// CollectionView 是合集列表项。
type CollectionView struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Color      string `json:"color"`
	CoverToken string `json:"coverToken,omitempty"`
	Count      int    `json:"count,omitempty"`
	CreatedAt  string `json:"createdAt,omitempty"`
	UpdatedAt  string `json:"updatedAt,omitempty"`
	LastUsedAt string `json:"lastUsedAt,omitempty"`
	Has        bool   `json:"has,omitempty"`
}

func (s *Server) handleCollections(w http.ResponseWriter, r *http.Request) {
	list, err := s.st.Collections()
	if err != nil {
		bad(w, err.Error())
		return
	}
	tk := r.URL.Query().Get("token")
	if tk != "" {
		has, err := s.st.CollectionsForToken(tk)
		if err != nil {
			bad(w, err.Error())
			return
		}
		items := make([]CollectionView, 0, len(list))
		for _, c := range list {
			items = append(items, CollectionView{ID: c.ID, Name: c.Name, Color: c.Color, CoverToken: c.CoverToken, Count: c.Count, LastUsedAt: c.LastUsedAt, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt, Has: has[c.ID]})
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
		return
	}
	items := make([]CollectionView, 0, len(list))
	for _, c := range list {
		items = append(items, CollectionView{ID: c.ID, Name: c.Name, Color: c.Color, CoverToken: c.CoverToken, Count: c.Count, LastUsedAt: c.LastUsedAt, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCollectionItems(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil || id <= 0 {
		bad(w, "合集 id 不合法")
		return
	}
	tokens, err := s.st.CollectionTokens(id)
	if err != nil {
		bad(w, err.Error())
		return
	}
	if tokens == nil {
		tokens = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id, "tokens": tokens})
}

var palette = []string{"#4f8cff", "#f2a33c", "#3fb950", "#d2a8ff", "#f778ba", "#39c5cf", "#e3b341", "#ff7b72"}

func (s *Server) handleCollectionsWrite(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Action     string   `json:"action"`
		ID         int64    `json:"id"`
		TargetID   int64    `json:"targetId"`
		Name       string   `json:"name"`
		Color      string   `json:"color"`
		CoverToken string   `json:"coverToken"`
		Tokens     []string `json:"tokens"`
	}
	if err := decodeJSON(r, &body); err != nil {
		badJSON(w)
		return
	}
	switch body.Action {
	case "create":
		name := strings.TrimSpace(body.Name)
		if name == "" {
			bad(w, "合集名不能为空")
			return
		}
		list, _ := s.st.Collections()
		color := body.Color
		if color == "" {
			color = palette[len(list)%len(palette)]
		}
		if len(body.Tokens) > 0 {
			id, existing, err := s.st.EnsureCollection(name, color, body.Tokens)
			if err != nil {
				bad(w, "保存合集失败："+err.Error())
				return
			}
			s.Bump(true)
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id, "existing": existing})
			return
		}
		id, err := s.st.CreateCollection(name, color)
		if err != nil {
			bad(w, "创建合集失败（可能重名）："+err.Error())
			return
		}
		s.Bump(true)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
	case "rename", "color":
		if body.ID <= 0 {
			bad(w, "合集 id 不合法")
			return
		}
		if err := s.st.UpdateCollection(body.ID, strings.TrimSpace(body.Name), body.Color); err != nil {
			bad(w, err.Error())
			return
		}
		s.Bump(true)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	case "merge":
		if body.ID <= 0 || body.TargetID <= 0 || body.ID == body.TargetID {
			bad(w, "合并合集参数不正确")
			return
		}
		if err := s.st.MergeCollection(body.ID, body.TargetID); err != nil {
			bad(w, err.Error())
			return
		}
		s.Bump(true)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	case "delete":
		if body.ID <= 0 {
			bad(w, "合集 id 不合法")
			return
		}
		if err := s.st.DeleteCollection(body.ID); err != nil {
			bad(w, err.Error())
			return
		}
		s.Bump(true)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	case "cover":
		if body.ID <= 0 {
			bad(w, "合集 id 不合法")
			return
		}
		token := strings.TrimSpace(body.CoverToken)
		if token != "" {
			tokens, err := s.st.CollectionTokens(body.ID)
			if err != nil {
				bad(w, err.Error())
				return
			}
			found := false
			for _, t := range tokens {
				if t == token {
					found = true
					break
				}
			}
			if !found {
				bad(w, "封面必须来自该合集中的条目")
				return
			}
		}
		if err := s.st.SetCollectionCover(body.ID, token); err != nil {
			bad(w, err.Error())
			return
		}
		s.Bump(true)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	case "add", "remove":
		if body.ID <= 0 || len(body.Tokens) == 0 {
			bad(w, "参数不完整")
			return
		}
		var err error
		if body.Action == "add" {
			err = s.st.AddToCollection(body.ID, body.Tokens)
		} else {
			err = s.st.RemoveFromCollection(body.ID, body.Tokens)
		}
		if err != nil {
			bad(w, err.Error())
			return
		}
		s.Bump(true)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		bad(w, "未知动作: "+body.Action)
	}
}
