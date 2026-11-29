package identity

import "testing"

func TestTokenRoundTrip(t *testing.T) {
	got := Token("YouTube", "dQw4w9WgXcQ")
	if got != "youtube@dQw4w9WgXcQ" {
		t.Fatalf("token = %q", got)
	}
	p, id, ok := ParseToken(got)
	if !ok || p != "youtube" || id != "dQw4w9WgXcQ" {
		t.Fatalf("parse = %q %q %v", p, id, ok)
	}
	// nativeID 里的特殊字符要能还原。
	got = Token("bilibili", "a/b@c")
	p, id, ok = ParseToken(got)
	if !ok || p != "bilibili" || id != "a/b@c" {
		t.Fatalf("special token = %q, parse = %q %q %v", got, p, id, ok)
	}
}

func TestProviderFromExtractor(t *testing.T) {
	cases := map[string]string{
		"Youtube":     "youtube",
		"YoutubeTab":  "youtube",
		"BiliBili":    "bilibili",
		"Twitter":     "x",
		"Niconico":    "niconico",
		"Generic":     "web",
		"SomeNewSite": "somenewsite",
	}
	for in, want := range cases {
		if got := ProviderFromExtractor(in, ""); got != want {
			t.Fatalf("%s -> %s, want %s", in, got, want)
		}
	}
}

func TestUIDStable(t *testing.T) {
	a := UID("youtube", "dQw4w9WgXcQ")
	b := UID("YouTube", "dQw4w9WgXcQ")
	if a == "" || a != b {
		t.Fatalf("uid mismatch: %q %q", a, b)
	}
	if a == UID("youtube", "DQW4W9WGXCQ") {
		t.Fatal("native id 大小写不应被折叠")
	}
}
