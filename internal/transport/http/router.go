package httptransport

import "net/http"

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/activities", h.CreateActivity)
	mux.HandleFunc("GET /api/v1/activities/{activity_id}", h.GetActivity)
	return h.logRequests(mux)
}
