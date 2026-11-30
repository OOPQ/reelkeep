package builtinsources

import (
	"fmt"
	"strings"

	"github.com/OOPQ/reelkeep/internal/rule"
	"github.com/OOPQ/reelkeep/internal/source"
)

func standardCapabilities() []string {
	return []string{"scrape", "detail", "cover", "download"}
}

func rank(key, label string) source.Rank {
	return source.Rank{Key: key, Label: label}
}

func rankPath(key, label, group, path string) source.Rank {
	r := source.Rank{Key: key, Label: label, Path: path}
	if group != "" {
		r.Group = group
	}
	return r
}

type fieldOption func(*rule.Field)

func field(selector string, opts ...fieldOption) rule.Field {
	f := rule.Field{Selector: selector}
	for _, opt := range opts {
		opt(&f)
	}
	return f
}

func attr(name string) fieldOption {
	return func(f *rule.Field) { f.Attr = name }
}

func text() fieldOption {
	return func(f *rule.Field) { f.Text = true }
}

func html() fieldOption {
	return func(f *rule.Field) { f.HTML = true }
}

func regex(expr string) fieldOption {
	return func(f *rule.Field) { f.Regex = expr }
}

func absolute() fieldOption {
	return func(f *rule.Field) { f.Absolute = true }
}

func jsonLD(path string) rule.Field {
	return rule.Field{JSONLD: path}
}

func jsonPath(expr string) rule.Field {
	return rule.Field{JSONPath: expr}
}

func rawRegex(expr string) rule.Field {
	return rule.Field{Raw: true, Regex: expr}
}

func headers(pairs ...string) map[string]string {
	if len(pairs)%2 != 0 {
		panic(fmt.Sprintf("headers 需要偶数个参数，实际 %d 个: %s", len(pairs), strings.Join(pairs, ", ")))
	}
	out := make(map[string]string, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		out[pairs[i]] = pairs[i+1]
	}
	return out
}

func retry(action string) rule.RetryRule {
	return rule.RetryRule{Action: action, RetryOnce: true}
}
