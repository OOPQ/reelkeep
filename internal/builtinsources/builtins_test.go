package builtinsources

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/OOPQ/reelkeep/internal/rule"
)

func TestPackagesValidate(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range Packages() {
		if p == nil {
			t.Fatal("nil package")
		}
		if seen[p.ID] {
			t.Fatalf("duplicate id %s", p.ID)
		}
		seen[p.ID] = true
		if len(p.List.Ranks) == 0 {
			t.Fatalf("%s has no ranks", p.ID)
		}
	}
	for _, id := range IDs() {
		if !seen[id] {
			t.Fatalf("IDs contains unknown package %s", id)
		}
	}
}

func TestPackagesMatchLegacyJSON(t *testing.T) {
	for _, p := range Packages() {
		legacyBytes, err := os.ReadFile(filepath.Join("..", "rule", "testdata", "legacy", p.ID+".json"))
		if err != nil {
			t.Fatalf("%s: %v", p.ID, err)
		}
		legacy, err := rule.Parse(legacyBytes, "")
		if err != nil {
			t.Fatalf("%s legacy parse: %v", p.ID, err)
		}
		builtinBytes, err := json.Marshal(p)
		if err != nil {
			t.Fatalf("%s marshal: %v", p.ID, err)
		}
		builtin, err := rule.Parse(builtinBytes, "")
		if err != nil {
			t.Fatalf("%s builtin parse: %v", p.ID, err)
		}
		if !reflect.DeepEqual(builtin, legacy) {
			t.Fatalf("%s generated definition does not match legacy JSON", p.ID)
		}
	}
}
