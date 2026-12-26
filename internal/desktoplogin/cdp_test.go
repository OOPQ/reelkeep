package desktoplogin

import (
	"context"
	"testing"
)

func TestDomainAllowed(t *testing.T) {
	domains := []string{".Example.com", "youtu.be"}
	cases := []struct {
		domain string
		want   bool
	}{
		{".example.com", true},
		{"example.com", true},
		{"sub.example.com", true},
		{"notexample.com", false},
		{"youtu.be", true},
		{"", false},
	}
	for _, tc := range cases {
		if got := domainAllowed(tc.domain, domains); got != tc.want {
			t.Errorf("domainAllowed(%q) = %v, want %v", tc.domain, got, tc.want)
		}
	}
}

func TestHostMatches(t *testing.T) {
	domains := []string{"example.com"}
	if !hostMatches("https://www.example.com/login", domains) {
		t.Fatal("expected login URL to match")
	}
	if hostMatches("https://other.org/", domains) {
		t.Fatal("unexpected match")
	}
}

func TestPreferPrefersRootPathThenLaterExpiry(t *testing.T) {
	root := Cookie{Name: "sid", Path: "/", Expires: 100}
	sub := Cookie{Name: "sid", Path: "/a", Expires: 999}
	if !prefer(root, sub) {
		t.Fatal("root path should win")
	}
	rootLater := Cookie{Name: "sid", Path: "/", Expires: 200}
	if !prefer(rootLater, root) {
		t.Fatal("later expiry should win")
	}
}

func TestCaptureRejectsInvalidPort(t *testing.T) {
	if _, err := Capture(context.Background(), 0, []string{"example.com"}); err == nil {
		t.Fatal("expected error for port 0")
	}
}
