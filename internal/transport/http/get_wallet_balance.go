package httptransport

import (
	"context"
	"net/http"
	"time"
)

const walletBalanceTimeout = 10 * time.Second

type walletBalanceResponse struct {
	BalanceKopecks int64  `json:"balance_kopecks"`
	Currency       string `json:"currency"`
}

// GetWalletBalance возвращает актуальный баланс StorageWallet, не раскрывая
// Tracker детали OAuth-токена и внешнего платёжного провайдера.
func (h *Handler) GetWalletBalance(w http.ResponseWriter, r *http.Request) {
	if h.getWalletBalance == nil {
		h.logger.ErrorContext(r.Context(), "get wallet balance failed", "error", "wallet balance getter is not configured")
		writeError(w, http.StatusInternalServerError, "internal_error", "Internal server error")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), walletBalanceTimeout)
	defer cancel()

	balance, err := h.getWalletBalance.Execute(ctx)
	if err != nil {
		h.logger.ErrorContext(r.Context(), "get wallet balance failed", "error", err)
		writeError(w, http.StatusBadGateway, "wallet_unavailable", "Wallet balance is temporarily unavailable")
		return
	}

	writeJSON(w, http.StatusOK, walletBalanceResponse{
		BalanceKopecks: balance.BalanceKopecks,
		Currency:       balance.Currency,
	})
}
