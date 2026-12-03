package api

import (
	"net/http"
)

// 稳定错误码：前端可以按 code 判断，不依赖中文 error 文案。
const (
	errInvalidRequest = "invalid_request"
	errInvalidJSON    = "invalid_json"
	errNotFound       = "not_found"
	errConflict       = "conflict"
	errTaskRunning    = "task_running"
	errScrapeFailed   = "scrape_failed"
	errChartFailed    = "chart_fetch_failed"
	errTranscode      = "transcode_failed"
	errDownload       = "download_failed"
	errDedupe         = "dedupe_unavailable"
	errTools          = "tool_install_failed"
	errForbidden      = "forbidden"
	errInternal       = "internal"

	// 源与下载引擎的稳定错误码。
	errInvalidQuality  = "invalid_quality"
	errInvalidEngine   = "invalid_engine"
	errInvalidWorkers  = "invalid_detail_workers"
	errInvalidDays     = "invalid_incremental_days"
	errSourceAuth      = "source_auth_required"
	errSourceBlocked   = "source_blocked"
	errSourceChallenge = "source_challenge"
	errYtDlpMissing    = "ytdlp_missing"
)

// writeAPIError 是统一错误响应入口。
// 旧的 error 字段必须保留：现有前端、测试和外部脚本都在读它。
func writeAPIError(w http.ResponseWriter, status int, code, message string, retryable bool) {
	writeAPIErrorExtra(w, status, code, message, retryable, nil)
}

func writeAPIErrorExtra(w http.ResponseWriter, status int, code, message string, retryable bool, extra map[string]any) {
	payload := map[string]any{
		"ok":        false,
		"error":     message,
		"code":      code,
		"message":   message,
		"retryable": retryable,
		"requestId": w.Header().Get("X-Request-Id"),
	}
	for k, v := range extra {
		payload[k] = v
	}
	writeJSON(w, status, payload)
}

// bad 兼容旧行为：业务错误用 HTTP 200 + ok:false。
func bad(w http.ResponseWriter, msg string) {
	writeAPIError(w, http.StatusOK, errInvalidRequest, msg, false)
}

func badJSON(w http.ResponseWriter) {
	writeAPIError(w, http.StatusBadRequest, errInvalidJSON, "invalid json", false)
}

func badCode(w http.ResponseWriter, code, msg string) {
	writeAPIError(w, http.StatusOK, code, msg, false)
}

func conflict(w http.ResponseWriter, code, msg string) {
	writeAPIError(w, http.StatusConflict, code, msg, true)
}

func upstream(w http.ResponseWriter, code, msg string) {
	writeAPIError(w, http.StatusBadGateway, code, msg, true)
}

func internalError(w http.ResponseWriter, msg string) {
	writeAPIError(w, http.StatusInternalServerError, errInternal, msg, true)
}

func forbidden(w http.ResponseWriter, msg string) {
	writeAPIError(w, http.StatusForbidden, errForbidden, msg, false)
}

// withRequestID 给每个请求分配可追踪的 ID，错误响应和日志都复用同一个。
func (s *Server) withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := randomKey()
		if len(id) > 12 {
			id = id[:12]
		}
		w.Header().Set("X-Request-Id", id)
		next.ServeHTTP(w, r)
	})
}
