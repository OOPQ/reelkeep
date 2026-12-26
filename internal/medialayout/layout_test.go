package medialayout

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestFileName(t *testing.T) {
	cases := []struct {
		source, display, want string
	}{
		{"pektino", "aaaa", "pektino@aaaa.mp4"},
		{"pektino", "aaaa.mp4", "pektino@aaaa.mp4"},
		{"pektino", "pektino@aaaa.mp4", "pektino@aaaa.mp4"},
		{"pektino", "Pektino@aaaa", "pektino@aaaa.mp4"},
		{"pektino", `dir\sub/aaaa.mp4`, "pektino@aaaa.mp4"},
		{"local", "b", "local@b.mp4"},
		{"", "b", "other@b.mp4"},
		{"pektino", "a:b*c?.mp4", "pektino@a_b_c_.mp4"},
		{"demo", "demo@42", "demo@42.mp4"},
		{"youtube", "dQw4w9WgXcQ", "youtube@dQw4w9WgXcQ.mp4"},
		{"demo", "CON", "demo@_CON.mp4"},
	}
	for _, c := range cases {
		if got := FileName(c.source, c.display); got != c.want {
			t.Errorf("FileName(%q,%q) = %q, want %q", c.source, c.display, got, c.want)
		}
		if got := FileName(c.source, c.want); got != c.want {
			t.Errorf("idempotent FileName(%q,%q) = %q, want %q", c.source, c.want, got, c.want)
		}
	}
}

func TestFileNameLength(t *testing.T) {
	name := FileName("pektino", strings.Repeat("长", 300)+".mp4")
	if n := len([]rune(name)); n > maxFileNameRunes {
		t.Fatalf("name too long: %d", n)
	}
	if !strings.HasPrefix(name, "pektino@") || !strings.HasSuffix(name, ".mp4") {
		t.Fatalf("unexpected name: %q", name)
	}
}

func TestWorkPathIsHiddenUnderMedia(t *testing.T) {
	content := t.TempDir()
	final, part := WorkPath(content, "demo@42")
	if filepath.Dir(final) != filepath.Join(content, WorkDirName) {
		t.Fatalf("work path = %s", final)
	}
	if part != final+".part" {
		t.Fatalf("part = %s", part)
	}
	if !IsWorkPath(content, part) || IsWorkPath(content, filepath.Join(content, "demo@42.mp4")) {
		t.Fatal("IsWorkPath misclassified")
	}
}

func TestParseFlat(t *testing.T) {
	src, display, ok := ParseFlat("pektino@aaaa")
	if !ok || src != "pektino" || display != "aaaa" {
		t.Fatalf("ParseFlat = %q,%q,%v", src, display, ok)
	}
	if _, _, ok := ParseFlat("plain"); ok {
		t.Fatal("plain name should not parse as flat")
	}
}

func TestUniqueStem(t *testing.T) {
	a := UniqueStem("demo", "same", "abcdef0123456789")
	b := UniqueStem("demo", "same", "abcdef0123456789")
	if a != b || a == "demo@same" {
		t.Fatalf("unique stem not deterministic: %q %q", a, b)
	}
	if a != "demo@same~abcdef01" {
		t.Fatalf("unexpected unique stem: %q", a)
	}
}
