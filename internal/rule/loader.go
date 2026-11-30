package rule

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"

	"github.com/OOPQ/reelkeep/internal/jsonx"
	"github.com/OOPQ/reelkeep/internal/source"
)

// Parse 从字节解析并校验一个解析器定义（测试与内部校验用）。
func Parse(b []byte) (*Package, error) {
	var p Package
	dec := json.NewDecoder(bytes.NewReader(jsonx.Clean(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return nil, err
	}
	p.normalize()
	if errs := p.Validate(); len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return &p, nil
}

func (p *Package) normalize() {
	p.BaseURL = strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	for i := range p.Hosts {
		p.Hosts[i] = strings.ToLower(strings.TrimSpace(p.Hosts[i]))
	}
	if p.Defaults.TimeoutSec <= 0 {
		p.Defaults.TimeoutSec = 15
	}
	if p.Defaults.MaxBytes <= 0 {
		p.Defaults.MaxBytes = 8 << 20
	}
	if p.List.PageStart <= 0 {
		p.List.PageStart = 1
	}
	if p.List.PageSize <= 0 {
		p.List.PageSize = 24
	}
	if p.List.Ranks == nil {
		p.List.Ranks = []source.Rank{}
	}
}
