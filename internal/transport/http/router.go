package httptransport

import "net/http"

func (h *Handler) Routes() http.Handler {
	api := http.NewServeMux()
	api.HandleFunc("POST /api/v1/activities", h.CreateActivity)
	api.HandleFunc("GET /api/v1/activities", h.ListActivities)
	api.HandleFunc("GET /api/v1/activities/{activity_id}", h.GetActivity)
	api.HandleFunc("GET /api/v1/auth/check", h.CheckAuth)
	api.HandleFunc("GET /api/v1/wallet", h.GetWalletBalance)

	router := http.NewServeMux()
	router.HandleFunc("GET /health", h.Health)
	router.HandleFunc("GET /ready", h.Ready)
	router.Handle("/api/v1/", h.authenticate(api))

	return h.logRequests(router)
}
