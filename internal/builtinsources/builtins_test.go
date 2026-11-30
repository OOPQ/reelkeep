package builtinsources

import "testing"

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
		if errs := p.Validate(); len(errs) > 0 {
			t.Fatalf("%s invalid: %v", p.ID, errs)
		}
	}
	if len(seen) != len(IDs()) {
		t.Fatalf("IDs count = %d, packages = %d", len(IDs()), len(seen))
	}
	for _, id := range IDs() {
		if !seen[id] {
			t.Fatalf("IDs contains unknown package %s", id)
		}
	}
}
