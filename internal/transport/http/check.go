package httptransport

import "net/http"

func (h *Handler) CheckAuth(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
