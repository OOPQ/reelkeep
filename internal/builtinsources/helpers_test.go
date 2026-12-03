package builtinsources

import (
	"reflect"
	"testing"

	"github.com/OOPQ/reelkeep/internal/rule"
	"github.com/OOPQ/reelkeep/internal/source"
)

func TestFieldHelpers(t *testing.T) {
	cases := []struct {
		name string
		got  rule.Field
		want rule.Field
	}{
		{
			name: "selector only",
			got:  field(".title"),
			want: rule.Field{Selector: ".title"},
		},
		{
			name: "attr absolute",
			got:  field("a", attr("href"), absolute()),
			want: rule.Field{Selector: "a", Attr: "href", Absolute: true},
		},
		{
			name: "text",
			got:  field(".title", text()),
			want: rule.Field{Selector: ".title", Text: true},
		},
		{
			name: "html",
			got:  field(".body", html()),
			want: rule.Field{Selector: ".body", HTML: true},
		},
		{
			name: "regex",
			got:  field("a", attr("href"), regex(`/video/(\d+)`)),
			want: rule.Field{Selector: "a", Attr: "href", Regex: `/video/(\d+)`},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !reflect.DeepEqual(tc.got, tc.want) {
				t.Fatalf("got %+v want %+v", tc.got, tc.want)
			}
		})
	}
}

func TestFieldSourceHelpers(t *testing.T) {
	if got := jsonLD("VideoObject.name"); !reflect.DeepEqual(got, rule.Field{JSONLD: "VideoObject.name"}) {
		t.Fatalf("jsonLD = %+v", got)
	}
	if got := jsonPath("$.data.url"); !reflect.DeepEqual(got, rule.Field{JSONPath: "$.data.url"}) {
		t.Fatalf("jsonPath = %+v", got)
	}
	if got := rawRegex(`data-src="([^"]+)"`); !reflect.DeepEqual(got, rule.Field{Raw: true, Regex: `data-src="([^"]+)"`}) {
		t.Fatalf("rawRegex = %+v", got)
	}
}

func TestRankHelpers(t *testing.T) {
	if got := rank("weekly", "周榜"); got != (source.Rank{Key: "weekly", Label: "周榜"}) {
		t.Fatalf("rank = %+v", got)
	}
	want := source.Rank{Key: "daily", Label: "日榜", Group: "榜单", Path: "/daily/{page}"}
	if got := rankPath("daily", "日榜", "榜单", "/daily/{page}"); got != want {
		t.Fatalf("rankPath = %+v want %+v", got, want)
	}
}

func TestHeaders(t *testing.T) {
	want := map[string]string{"Referer": "{baseUrl}/", "X-Test": "1"}
	if got := headers("Referer", "{baseUrl}/", "X-Test", "1"); !reflect.DeepEqual(got, want) {
		t.Fatalf("headers = %+v want %+v", got, want)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("odd headers should panic")
		}
	}()
	headers("Referer")
}

func TestPackagesStableOrder(t *testing.T) {
	want := []string{"hanime1", "hsex", "pektino", "qise"}
	got := make([]string, 0, len(Packages()))
	for _, pkg := range Packages() {
		got = append(got, pkg.ID)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("package order = %v want %v", got, want)
	}
	if !reflect.DeepEqual(IDs(), want) {
		t.Fatalf("IDs = %v want %v", IDs(), want)
	}
}
