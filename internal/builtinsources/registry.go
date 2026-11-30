package builtinsources

import "github.com/OOPQ/reelkeep/internal/rule"

// Packages returns the site parsers compiled into Reelkeep.
// These replace the former JSON source packages that were seeded into the user source directory.
func Packages() []*rule.Package {
	return []*rule.Package{
		hanime1(),
		hsex(),
		pektino(),
		qiseVideo(),
		qise(),
	}
}

// IDs returns the built-in parser IDs.
func IDs() []string {
	return []string{
		"hanime1",
		"hsex",
		"pektino",
		"qise-video",
		"qise",
	}
}
