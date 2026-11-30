package store

import "strings"

// TokenLifecycle marks chart entries that still exist in the database but are
// no longer active in the media library: recycled items and permanent deletions.
// The returned map is keyed by the caller's token strings.
func (s *Store) TokenLifecycle(tokens, uids []string) (map[string]string, error) {
	tokenSet := make(map[string]bool, len(tokens))
	uidTokens := make(map[string][]string, len(uids))
	uniqueTokens := make([]string, 0, len(tokens))
	uniqueUIDs := make([]string, 0, len(uids))
	seenToken := make(map[string]bool, len(tokens))
	seenUID := make(map[string]bool, len(uids))
	for _, token := range tokens {
		token = strings.TrimSpace(token)
		if token == "" || seenToken[token] {
			continue
		}
		seenToken[token] = true
		tokenSet[token] = true
		uniqueTokens = append(uniqueTokens, token)
	}
	for _, uid := range uids {
		uid = strings.TrimSpace(uid)
		if uid == "" || seenUID[uid] {
			continue
		}
		seenUID[uid] = true
		uniqueUIDs = append(uniqueUIDs, uid)
	}
	for i, token := range tokens {
		if i >= len(uids) {
			break
		}
		uid := strings.TrimSpace(uids[i])
		if uid == "" {
			continue
		}
		uidTokens[uid] = append(uidTokens[uid], token)
	}
	out := make(map[string]string)
	if len(uniqueTokens) == 0 && len(uniqueUIDs) == 0 {
		return out, nil
	}

	// Match either the current token or the stable uid. This catches entries
	// whose token was migrated after the chart snapshot was captured.
	for _, table := range []struct {
		name   string
		status string
	}{
		{name: "items", status: "recycled"},
		{name: "deleted_tokens", status: "deleted"},
	} {
		for start := 0; start < len(uniqueTokens) || start < len(uniqueUIDs); start += 300 {
			tokenChunk := sliceChunk(uniqueTokens, start, 300)
			uidChunk := sliceChunk(uniqueUIDs, start, 300)
			var where []string
			var args []any
			if len(tokenChunk) > 0 {
				where = append(where, "token IN ("+placeholders(len(tokenChunk))+")")
				for _, token := range tokenChunk {
					args = append(args, token)
				}
			}
			if len(uidChunk) > 0 {
				where = append(where, "uid IN ("+placeholders(len(uidChunk))+")")
				for _, uid := range uidChunk {
					args = append(args, uid)
				}
			}
			if len(where) == 0 {
				break
			}
			q := "SELECT token, COALESCE(uid,'') FROM " + table.name
			if table.name == "items" {
				q += " WHERE status='recycled' AND (" + strings.Join(where, " OR ") + ")"
			} else {
				q += " WHERE " + strings.Join(where, " OR ")
			}
			rows, err := s.db.Query(q, args...)
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				var token, uid string
				if err := rows.Scan(&token, &uid); err != nil {
					rows.Close()
					return nil, err
				}
				if tokenSet[token] {
					out[token] = table.status
				}
				for _, original := range uidTokens[uid] {
					if out[original] != "deleted" {
						out[original] = table.status
					}
				}
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return nil, err
			}
			rows.Close()
		}
	}
	return out, nil
}

func sliceChunk(values []string, start, size int) []string {
	if start >= len(values) {
		return nil
	}
	end := start + size
	if end > len(values) {
		end = len(values)
	}
	return values[start:end]
}

func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}
