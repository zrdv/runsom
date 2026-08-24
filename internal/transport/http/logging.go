package httptransport

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

type responseMetrics struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (w *responseMetrics) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseMetrics) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	written, err := w.ResponseWriter.Write(body)
	w.bytes += written
	return written, err
}

func (h *Handler) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startedAt := time.Now()
		metrics := &responseMetrics{ResponseWriter: w}

		next.ServeHTTP(metrics, r)

		status := metrics.status
		if status == 0 {
			status = http.StatusOK
		}
		attributes := []any{
			"http_method", r.Method,
			"http_route", r.Pattern,
			"http_path", r.URL.Path,
			"http_status", status,
			"response_bytes", metrics.bytes,
			"duration_ms", time.Since(startedAt).Milliseconds(),
		}
		logHTTPResponse(r.Context(), h.logger, status, attributes)
	})
}

func logHTTPResponse(ctx context.Context, logger *slog.Logger, status int, attributes []any) {
	switch {
	case status >= http.StatusInternalServerError:
		logger.ErrorContext(ctx, "http request", attributes...)
	case status >= http.StatusBadRequest:
		logger.WarnContext(ctx, "http request", attributes...)
	default:
		logger.InfoContext(ctx, "http request", attributes...)
	}
}
