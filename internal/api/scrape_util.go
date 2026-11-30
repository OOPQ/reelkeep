package api

import "github.com/OOPQ/reelkeep/internal/source"

func hasCap(caps []string, want string) bool {
	for _, c := range caps {
		if c == want {
			return true
		}
	}
	return false
}

func hasRank(ranks []source.Rank, key string) bool {
	for _, r := range ranks {
		if r.Key == key {
			return true
		}
	}
	return false
}
