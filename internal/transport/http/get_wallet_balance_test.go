package httptransport

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zrdv/runsom/internal/application"
)

type fakeWalletBalanceGetter struct {
	execute func(context.Context) (application.WalletBalance, error)
}

func (getter fakeWalletBalanceGetter) Execute(ctx context.Context) (application.WalletBalance, error) {
	return getter.execute(ctx)
}

func TestHandlerGetWalletBalance(t *testing.T) {
	getter := fakeWalletBalanceGetter{
		execute: func(ctx context.Context) (application.WalletBalance, error) {
			if _, ok := ctx.Deadline(); !ok {
				t.Error("wallet balance context has no deadline")
			}
			return application.WalletBalance{BalanceKopecks: 25000, Currency: "RUB"}, nil
		},
	}
	handler := NewHandler(unexpectedActivitySubmitter(t), unexpectedActivityGetter(t), nil, WithWalletBalanceGetter(getter))
	response := httptest.NewRecorder()

	handler.Routes().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/wallet", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", response.Code, response.Body.String())
	}
	var got walletBalanceResponse
	if err := json.NewDecoder(response.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	want := walletBalanceResponse{BalanceKopecks: 25000, Currency: "RUB"}
	if got != want {
		t.Errorf("response = %+v, want %+v", got, want)
	}
}

func TestHandlerGetWalletBalanceUnavailable(t *testing.T) {
	getter := fakeWalletBalanceGetter{
		execute: func(context.Context) (application.WalletBalance, error) {
			return application.WalletBalance{}, errors.New("provider unavailable")
		},
	}
	handler := NewHandler(unexpectedActivitySubmitter(t), unexpectedActivityGetter(t), nil, WithWalletBalanceGetter(getter))
	response := httptest.NewRecorder()

	handler.Routes().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/wallet", nil))

	if response.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502; body = %s", response.Code, response.Body.String())
	}
	var got errorResponse
	if err := json.NewDecoder(response.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Error.Code != "wallet_unavailable" {
		t.Errorf("error code = %q, want wallet_unavailable", got.Error.Code)
	}
}

func TestHandlerGetWalletBalanceRequiresConfiguration(t *testing.T) {
	handler := NewHandler(unexpectedActivitySubmitter(t), unexpectedActivityGetter(t), nil)
	response := httptest.NewRecorder()

	handler.Routes().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/wallet", nil))

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500; body = %s", response.Code, response.Body.String())
	}
}

func TestHandlerProtectsWalletBalanceWithBearerToken(t *testing.T) {
	token := strings.Repeat("w", 64)
	called := false
	getter := fakeWalletBalanceGetter{
		execute: func(context.Context) (application.WalletBalance, error) {
			called = true
			return application.WalletBalance{}, nil
		},
	}
	handler := NewHandler(unexpectedActivitySubmitter(t), unexpectedActivityGetter(t), nil, WithAPIBearerToken(token), WithWalletBalanceGetter(getter))
	response := httptest.NewRecorder()

	handler.Routes().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/wallet", nil))

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", response.Code)
	}
	if called {
		t.Fatal("wallet balance getter called without valid token")
	}
}
