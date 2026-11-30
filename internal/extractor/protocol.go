// Package extractor implements the native extractor host protocol.
package extractor

import "encoding/json"

const ProtocolVersion = 1

type Request struct {
	ID     int64  `json:"id"`
	Method string `json:"method"`
	Params any    `json:"params,omitempty"`
}

type Response struct {
	ID     int64           `json:"id"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *Error          `json:"error,omitempty"`
}

type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string {
	if e == nil {
		return "extractor error"
	}
	if e.Code == "" {
		return e.Message
	}
	return e.Code + ": " + e.Message
}

type Handshake struct {
	Protocol     int      `json:"protocol"`
	ID           string   `json:"id"`
	Version      string   `json:"version"`
	Capabilities []string `json:"capabilities"`
}

type Row struct {
	ID           string            `json:"id"`
	Title        string            `json:"title,omitempty"`
	PageURL      string            `json:"pageUrl,omitempty"`
	Cover        string            `json:"cover,omitempty"`
	Duration     string            `json:"duration,omitempty"`
	Seconds      string            `json:"seconds,omitempty"`
	Playable     string            `json:"playable,omitempty"`
	DownloadMode string            `json:"downloadMode,omitempty"`
	Headers      map[string]string `json:"headers,omitempty"`
	Extra        map[string]any    `json:"extra,omitempty"`
}

type ListParams struct {
	Rank    string `json:"rank"`
	Page    int    `json:"page"`
	Limit   int    `json:"limit"`
	BaseURL string `json:"baseUrl,omitempty"`
}

type ListResult struct {
	Rows []Row `json:"rows"`
}

type DetailParams struct {
	ID  string `json:"id"`
	Row Row    `json:"row"`
}

type DetailResult struct {
	Row Row `json:"row"`
}

type ResolveParams struct {
	ID  string `json:"id"`
	Row Row    `json:"row"`
}

type ResolveResult struct {
	URL          string            `json:"url"`
	Mode         string            `json:"mode"`
	Headers      map[string]string `json:"headers,omitempty"`
	RefreshOn410 bool              `json:"refreshOn410,omitempty"`
	UseAuth      bool              `json:"useAuth,omitempty"`
}

type URLParams struct {
	URL string `json:"url"`
}

type URLResult struct {
	Row Row `json:"row"`
}

type PlaylistParams struct {
	URL string `json:"url"`
}

type PlaylistResult struct {
	Rows []Row  `json:"rows"`
	Name string `json:"name,omitempty"`
}
