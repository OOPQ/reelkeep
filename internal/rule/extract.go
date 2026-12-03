package rule

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/theory/jsonpath"
)

// parseHTML 把响应字节变成可查询的文档。
func parseHTML(b []byte) (*goquery.Document, error) {
	return goquery.NewDocumentFromReader(bytes.NewReader(b))
}

// extractHTMLFields 在 scope（列表项）或整篇文档里提取字段。
func extractHTMLFields(doc *goquery.Document, scope *goquery.Selection, fields map[string]Field, pageURL *url.URL) (map[string]string, error) {
	out := make(map[string]string, len(fields))
	for name, f := range fields {
		v, err := extractHTMLField(doc, scope, f, pageURL)
		if err != nil {
			return nil, fmt.Errorf("字段 %s: %w", name, err)
		}
		out[name] = v
	}
	return out, nil
}

// extractHTMLField 提取单个 HTML 字段；alternatives 按顺序尝试，取第一个非空值。
func extractHTMLField(doc *goquery.Document, scope *goquery.Selection, f Field, pageURL *url.URL) (string, error) {
	if len(f.Alternatives) > 0 {
		for _, alt := range f.Alternatives {
			v, err := extractHTMLField(doc, scope, alt, pageURL)
			if err != nil {
				return "", err
			}
			if strings.TrimSpace(v) != "" {
				return v, nil
			}
		}
		return "", nil
	}
	if f.Raw {
		return rawField(doc, f, pageURL), nil
	}
	if f.Selector == "" {
		return "", fmt.Errorf("HTML 页面必须用 selector")
	}
	var node *goquery.Selection
	if scope != nil {
		node = scope.Find(f.Selector).First()
		if node.Length() == 0 && scope.Is(f.Selector) {
			node = scope
		}
	} else {
		node = doc.Find(f.Selector).First()
	}
	var v string
	if node.Length() > 0 {
		switch {
		case f.Attr != "":
			v, _ = node.Attr(f.Attr)
		case f.HTML:
			v, _ = node.Html()
		default:
			v = node.Text()
		}
	}
	return postProcess(v, f, pageURL), nil
}

// extractJSONFields 在 JSON 对象（列表项或接口响应）上按 RFC 9535 取值。
func extractJSONFields(root any, fields map[string]Field) (map[string]string, error) {
	out := make(map[string]string, len(fields))
	for name, f := range fields {
		v, err := extractJSONField(root, f)
		if err != nil {
			return nil, fmt.Errorf("字段 %s: %w", name, err)
		}
		out[name] = v
	}
	return out, nil
}

// extractJSONField 提取单个 JSON 字段；alternatives 按顺序尝试。
func extractJSONField(root any, f Field) (string, error) {
	if len(f.Alternatives) > 0 {
		for _, alt := range f.Alternatives {
			v, err := extractJSONField(root, alt)
			if err != nil {
				return "", err
			}
			if strings.TrimSpace(v) != "" {
				return v, nil
			}
		}
		return "", nil
	}
	if f.JSONPath == "" {
		return "", fmt.Errorf("JSON 页面必须用 jsonPath")
	}
	p, err := jsonpath.Parse(f.JSONPath)
	if err != nil {
		return "", err
	}
	nodes := p.Select(root)
	if len(nodes) == 0 {
		return f.Default, nil
	}
	v, err := scalarString(nodes[0])
	if err != nil {
		return "", err
	}
	return postProcess(v, f, nil), nil
}

// extractDetailFields 提取详情页字段：selector 与 schema.org JSON-LD 可混用。
func extractDetailFields(doc *goquery.Document, fields map[string]Field, pageURL *url.URL) (map[string]string, error) {
	out := make(map[string]string, len(fields))
	for name, f := range fields {
		v, err := extractDetailField(doc, f, pageURL)
		if err != nil {
			return nil, fmt.Errorf("字段 %s: %w", name, err)
		}
		out[name] = v
	}
	return out, nil
}

// extractDetailField 提取单个详情字段；alternatives 按顺序尝试。
func extractDetailField(doc *goquery.Document, f Field, pageURL *url.URL) (string, error) {
	if len(f.Alternatives) > 0 {
		for _, alt := range f.Alternatives {
			v, err := extractDetailField(doc, alt, pageURL)
			if err != nil {
				return "", err
			}
			if strings.TrimSpace(v) != "" {
				return v, nil
			}
		}
		return "", nil
	}
	switch {
	case f.Raw:
		return rawField(doc, f, pageURL), nil
	case f.JSONLD != "":
		v, err := extractJSONLD(doc, f.JSONLD)
		if err != nil {
			return "", err
		}
		return postProcess(v, f, pageURL), nil
	case f.Selector != "":
		node := doc.Find(f.Selector).First()
		var v string
		if node.Length() > 0 {
			switch {
			case f.Attr != "":
				v, _ = node.Attr(f.Attr)
			case f.HTML:
				v, _ = node.Html()
			default:
				v = node.Text()
			}
		}
		return postProcess(v, f, pageURL), nil
	default:
		return "", fmt.Errorf("详情页需要 selector 或 jsonld")
	}
}

// jsonLDObject 取第一个指定 @type 的 JSON-LD 对象（如 ItemList）。
func jsonLDObject(doc *goquery.Document, typ string) (any, error) {
	for _, o := range collectJSONLD(doc) {
		if hasType(o, typ) {
			return o, nil
		}
	}
	return nil, fmt.Errorf("页面里没有 %s 类型的 JSON-LD", typ)
}

// extractJSONLD 从 schema.org JSON-LD 里取字段，例如 VideoObject.duration。
func extractJSONLD(doc *goquery.Document, expr string) (string, error) {
	objs := collectJSONLD(doc)
	seg, rest := splitFirst(expr)
	typ, idx := seg, -1
	if m := regexp.MustCompile(`^([A-Za-z0-9]+)(?:\[(\d+)\])?$`).FindStringSubmatch(seg); m != nil {
		typ = m[1]
		if m[2] != "" {
			idx, _ = strconv.Atoi(m[2])
		}
	}
	var matches []any
	for _, o := range objs {
		if hasType(o, typ) {
			matches = append(matches, o)
		}
	}
	if len(matches) == 0 {
		return "", nil
	}
	i := 0
	if idx >= 0 {
		if idx >= len(matches) {
			return "", nil
		}
		i = idx
	}
	v, ok := lookupPath(matches[i], rest)
	if !ok {
		return "", nil
	}
	s, err := scalarString(v)
	if err != nil {
		return "", nil
	}
	return s, nil
}

func collectJSONLD(doc *goquery.Document) []any {
	var out []any
	doc.Find(`script[type="application/ld+json"]`).Each(func(_ int, s *goquery.Selection) {
		raw := strings.TrimSpace(s.Text())
		if raw == "" {
			return
		}
		var v any
		if json.Unmarshal([]byte(raw), &v) != nil {
			return
		}
		out = append(out, flattenJSONLD(v)...)
	})
	return out
}

func flattenJSONLD(v any) []any {
	switch x := v.(type) {
	case []any:
		var out []any
		for _, item := range x {
			out = append(out, flattenJSONLD(item)...)
		}
		return out
	case map[string]any:
		if g, ok := x["@graph"]; ok {
			return flattenJSONLD(g)
		}
		return []any{x}
	default:
		return nil
	}
}

func hasType(v any, typ string) bool {
	m, ok := v.(map[string]any)
	if !ok {
		return false
	}
	switch t := m["@type"].(type) {
	case string:
		return t == typ
	case []any:
		for _, x := range t {
			if s, ok := x.(string); ok && s == typ {
				return true
			}
		}
	}
	return false
}

// lookupPath 解析 "interactionStatistic[0].userInteractionCount" 这类路径。
func lookupPath(v any, path string) (any, bool) {
	if path == "" {
		return v, true
	}
	for _, seg := range strings.Split(path, ".") {
		name, idx := seg, -1
		if i := strings.Index(seg, "["); i >= 0 {
			name = seg[:i]
			if j := strings.Index(seg, "]"); j > i {
				idx, _ = strconv.Atoi(seg[i+1 : j])
			}
		}
		m, ok := v.(map[string]any)
		if !ok {
			return nil, false
		}
		nv, ok := m[name]
		if !ok {
			return nil, false
		}
		if idx >= 0 {
			arr, ok := nv.([]any)
			if !ok || idx >= len(arr) {
				return nil, false
			}
			nv = arr[idx]
		}
		v = nv
	}
	return v, true
}

func splitFirst(expr string) (string, string) {
	if i := strings.Index(expr, "."); i >= 0 {
		return expr[:i], expr[i+1:]
	}
	return expr, ""
}

func scalarString(v any) (string, error) {
	switch x := v.(type) {
	case string:
		return x, nil
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64), nil
	case bool:
		return strconv.FormatBool(x), nil
	case nil:
		return "", nil
	default:
		return "", fmt.Errorf("不是标量（%T）", v)
	}
}

// rawField 对整页 HTML 做正则匹配（用于 URL 藏在内联脚本里的站点）。
func rawField(doc *goquery.Document, f Field, pageURL *url.URL) string {
	raw, err := goquery.OuterHtml(doc.Selection)
	if err != nil {
		return f.Default
	}
	re, err := regexp.Compile(f.Regex)
	if err != nil {
		return f.Default
	}
	m := re.FindStringSubmatch(raw)
	v := ""
	if len(m) > 1 {
		v = m[1]
	} else if len(m) == 1 {
		v = m[0]
	}
	nf := f
	nf.Regex = ""
	return postProcess(html.UnescapeString(v), nf, pageURL)
}

func postProcess(v string, f Field, pageURL *url.URL) string {
	if f.Regex != "" {
		if re, err := regexp.Compile(f.Regex); err == nil {
			if m := re.FindStringSubmatch(v); len(m) > 1 {
				v = m[1]
			} else if len(m) == 1 {
				v = m[0]
			} else {
				v = ""
			}
		}
	}
	trim := true
	if f.Trim != nil {
		trim = *f.Trim
	}
	if trim {
		v = strings.TrimSpace(v)
	}
	if f.Absolute && v != "" {
		v = resolveURL(pageURL, v)
	}
	if v == "" {
		v = f.Default
	}
	return v
}

func resolveURL(base *url.URL, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	if strings.HasPrefix(ref, "//") && base != nil {
		ref = base.Scheme + ":" + ref
	}
	u, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	if base != nil {
		return base.ResolveReference(u).String()
	}
	return u.String()
}

// subst 替换 {baseUrl} {id} {rank} {page} 等占位符。
func subst(tpl string, vars map[string]string) string {
	return tplPattern.ReplaceAllStringFunc(tpl, func(m string) string {
		key := m[1 : len(m)-1]
		if v, ok := vars[key]; ok {
			return v
		}
		return m
	})
}

// toSeconds 把 ISO 8601 / 1:02:33 / 6:20 转成秒，并给出规范时长文本。
func toSeconds(v string) (int, string) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, ""
	}
	if m := regexp.MustCompile(`^P(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+(?:\.\d+)?)S)?)?$`).FindStringSubmatch(v); m != nil {
		h, _ := strconv.Atoi(m[1])
		min, _ := strconv.Atoi(m[2])
		sec, _ := strconv.ParseFloat(m[3], 64)
		total := h*3600 + min*60 + int(sec)
		return total, formatDuration(total)
	}
	if m := regexp.MustCompile(`^(\d+):(\d+):(\d+(?:\.\d+)?)$`).FindStringSubmatch(v); m != nil {
		h, _ := strconv.Atoi(m[1])
		min, _ := strconv.Atoi(m[2])
		sec, _ := strconv.ParseFloat(m[3], 64)
		total := h*3600 + min*60 + int(sec)
		return total, formatDuration(total)
	}
	if m := regexp.MustCompile(`^(\d+):(\d+(?:\.\d+)?)$`).FindStringSubmatch(v); m != nil {
		min, _ := strconv.Atoi(m[1])
		sec, _ := strconv.ParseFloat(m[2], 64)
		total := min*60 + int(sec)
		return total, formatDuration(total)
	}
	if n, err := strconv.Atoi(v); err == nil && n >= 0 {
		return n, formatDuration(n)
	}
	return 0, v
}

func formatDuration(total int) string {
	if total <= 0 {
		return ""
	}
	if total >= 3600 {
		return fmt.Sprintf("%02d:%02d:%02d", total/3600, total%3600/60, total%60)
	}
	return fmt.Sprintf("%02d:%02d", total/60, total%60)
}
