package ytdlp

import "testing"

func TestFormatSelector(t *testing.T) {
	cases := map[string]string{
		"":      "bv*+ba/b",
		"best":  "bv*+ba/b",
		"1080":  "bv*[height<=1080]+ba/b[height<=1080]/b",
		"720":   "bv*[height<=720]+ba/b[height<=720]/b",
		"bogus": "bv*+ba/b",
		" 480 ": "bv*[height<=480]+ba/b[height<=480]/b",
		"2160":  "bv*[height<=2160]+ba/b[height<=2160]/b",
	}
	for in, want := range cases {
		if got := FormatSelector(in); got != want {
			t.Fatalf("FormatSelector(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSubtitleLangs(t *testing.T) {
	got := SubtitleLangs(" ZH, en; zh  fr\n")
	want := []string{"zh", "en", "fr"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
	if len(SubtitleLangs("")) != 0 {
		t.Fatal("empty langs should be empty")
	}
}
