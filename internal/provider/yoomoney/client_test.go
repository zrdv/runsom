package yoomoney

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/application"
	"github.com/zrdv/runsom/internal/domain"
)

const (
	testAccessToken   = "test-access-token"
	testTargetAccount = "410010000000000"
)

func TestClientPreparePayout(t *testing.T) {
	activityID := uuid.New()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		assertYooMoneyRequest(t, request, url.Values{
			"pattern_id": {"p2p"},
			"to":         {testTargetAccount},
			"amount_due": {"1500.05"},
			"comment":    {"Runsom: награда за активность " + activityID.String()},
			"message":    {"Runsom: награда за активность"},
			"label":      {activityID.String()},
		})
		io.WriteString(w, `{"status":"success","request_id":"request-123","contract_amount":1515.06}`)
	}))
	defer server.Close()

	client := newTestClient(t, server.URL)
	got, err := client.PreparePayout(context.Background(), activityID, 150005)
	if err != nil {
		t.Fatalf("PreparePayout() error = %v", err)
	}
	want := application.PreparePayoutResult{
		Status:                application.PreparePayoutStatusSuccess,
		RequestID:             "request-123",
		ContractAmountKopecks: 151506,
	}
	if got != want {
		t.Errorf("PreparePayout() = %+v, want %+v", got, want)
	}
}

func TestClientGetWalletBalance(t *testing.T) {
	tests := []struct {
		name     string
		response string
	}{
		{name: "numeric values", response: `{"balance":250.05,"currency":643}`},
		{name: "string values", response: `{"balance":"250.05","currency":"643"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
				assertYooMoneyRequest(t, request, url.Values{})
				io.WriteString(w, tt.response)
			}))
			defer server.Close()

			got, err := newTestClient(t, server.URL).GetWalletBalance(context.Background())
			if err != nil {
				t.Fatalf("GetWalletBalance() error = %v", err)
			}
			want := application.WalletBalance{BalanceKopecks: 25005, Currency: "RUB"}
			if got != want {
				t.Errorf("GetWalletBalance() = %+v, want %+v", got, want)
			}
		})
	}
}

func TestClientGetWalletBalanceRejectsProviderAndMalformedResponses(t *testing.T) {
	tests := []struct {
		name     string
		response string
	}{
		{name: "provider error", response: `{"error":"authorization_reject"}`},
		{name: "missing balance", response: `{"currency":643}`},
		{name: "unsupported currency", response: `{"balance":250,"currency":840}`},
		{name: "invalid amount", response: `{"balance":1.001,"currency":643}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				io.WriteString(w, tt.response)
			}))
			defer server.Close()

			_, err := newTestClient(t, server.URL).GetWalletBalance(context.Background())
			if err == nil {
				t.Fatal("GetWalletBalance() error = nil, want response error")
			}
		})
	}
}

func TestClientPreparePayoutHandlesRefusals(t *testing.T) {
	tests := []struct {
		name          string
		providerCode  string
		failureReason domain.PayoutFailureReason
		retryable     bool
	}{
		{name: "insufficient funds", providerCode: "not_enough_funds", failureReason: domain.PayoutFailureInsufficientFunds},
		{name: "permanent refusal", providerCode: "payee_not_found", failureReason: domain.PayoutFailureProviderRefused},
		{name: "unknown technical error", providerCode: "temporary_failure", retryable: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				io.WriteString(w, `{"status":"refused","error":"`+tt.providerCode+`"}`)
			}))
			defer server.Close()

			got, err := newTestClient(t, server.URL).PreparePayout(context.Background(), uuid.New(), 5000)
			if err != nil {
				t.Fatalf("PreparePayout() error = %v", err)
			}
			if got.Status != application.PreparePayoutStatusRefused || got.ProviderErrorCode != tt.providerCode {
				t.Errorf("PreparePayout() = %+v, want refusal %q", got, tt.providerCode)
			}
			if got.FailureReason != tt.failureReason || got.Retryable != tt.retryable {
				t.Errorf("normalized refusal = (%q, %t), want (%q, %t)", got.FailureReason, got.Retryable, tt.failureReason, tt.retryable)
			}
		})
	}
}

func TestClientPayPayout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		assertYooMoneyRequest(t, request, url.Values{
			"request_id":   {"request-123"},
			"money_source": {"wallet"},
		})
		io.WriteString(w, `{"status":"success","payment_id":"payment-456","credit_amount":"1500.05"}`)
	}))
	defer server.Close()

	got, err := newTestClient(t, server.URL).PayPayout(context.Background(), "request-123")
	if err != nil {
		t.Fatalf("PayPayout() error = %v", err)
	}
	want := application.PayPayoutResult{
		Status:                application.PayPayoutStatusSuccess,
		PaymentID:             "payment-456",
		CreditedAmountKopecks: 150005,
	}
	if got != want {
		t.Errorf("PayPayout() = %+v, want %+v", got, want)
	}
}

func TestClientPayPayoutHandlesIntermediateAndUnknownStatuses(t *testing.T) {
	tests := []struct {
		name       string
		response   string
		wantStatus application.PayPayoutStatus
		wantRetry  time.Duration
	}{
		{name: "in progress", response: `{"status":"in_progress","next_retry":45000}`, wantStatus: application.PayPayoutStatusInProgress, wantRetry: 45 * time.Second},
		{name: "unknown", response: `{"status":"new_provider_status"}`, wantStatus: application.PayPayoutStatusUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				io.WriteString(w, tt.response)
			}))
			defer server.Close()

			got, err := newTestClient(t, server.URL).PayPayout(context.Background(), "request-123")
			if err != nil {
				t.Fatalf("PayPayout() error = %v", err)
			}
			if got.Status != tt.wantStatus || got.RetryAfter != tt.wantRetry {
				t.Errorf("PayPayout() = %+v, want status %q and retry %v", got, tt.wantStatus, tt.wantRetry)
			}
		})
	}
}

func TestClientPayPayoutNormalizesTerminalRefusal(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"status":"refused","error":"not_enough_funds"}`)
	}))
	defer server.Close()

	got, err := newTestClient(t, server.URL).PayPayout(context.Background(), "request-123")
	if err != nil {
		t.Fatalf("PayPayout() error = %v", err)
	}
	if got.Status != application.PayPayoutStatusRefused || got.FailureReason != domain.PayoutFailureInsufficientFunds || got.ProviderErrorCode != "not_enough_funds" {
		t.Errorf("PayPayout() = %+v, want terminal insufficient-funds refusal", got)
	}
}

func TestClientDoesNotExposeAccessTokenInErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}))
	defer server.Close()

	_, err := newTestClient(t, server.URL).PayPayout(context.Background(), "request-123")
	if err == nil {
		t.Fatal("PayPayout() error = nil, want HTTP error")
	}
	if strings.Contains(err.Error(), testAccessToken) {
		t.Fatal("PayPayout() error exposes access token")
	}
}

func TestClientReturnsMalformedResponseError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"status":"success","credit_amount":1.001}`)
	}))
	defer server.Close()

	_, err := newTestClient(t, server.URL).PayPayout(context.Background(), "request-123")
	if err == nil || !strings.Contains(err.Error(), "invalid amount") {
		t.Fatalf("PayPayout() error = %v, want invalid amount", err)
	}
}

func TestNewClientValidatesDependencies(t *testing.T) {
	_, err := NewClient(nil, testAccessToken, testTargetAccount)
	if err == nil {
		t.Fatal("NewClient(nil) error = nil")
	}

	_, err = NewClient(http.DefaultClient, "", testTargetAccount)
	if err == nil {
		t.Fatal("NewClient(empty token) error = nil")
	}

	_, err = NewClient(http.DefaultClient, testAccessToken, "")
	if err == nil {
		t.Fatal("NewClient(empty target) error = nil")
	}
}

func newTestClient(t *testing.T, endpoint string) *Client {
	t.Helper()
	client, err := NewClient(http.DefaultClient, testAccessToken, testTargetAccount)
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	client.requestPaymentURL = endpoint
	client.processPaymentURL = endpoint
	client.accountInfoURL = endpoint
	return client
}

func assertYooMoneyRequest(t *testing.T, request *http.Request, wantForm url.Values) {
	t.Helper()
	if request.Method != http.MethodPost {
		t.Errorf("method = %s, want POST", request.Method)
	}
	if got := request.Header.Get("Authorization"); got != "Bearer "+testAccessToken {
		t.Errorf("Authorization = %q, want bearer token", got)
	}
	if got := request.Header.Get("Content-Type"); got != "application/x-www-form-urlencoded" {
		t.Errorf("Content-Type = %q", got)
	}
	if err := request.ParseForm(); err != nil {
		t.Fatalf("ParseForm(): %v", err)
	}
	if request.Form.Encode() != wantForm.Encode() {
		t.Errorf("form = %q, want %q", request.Form.Encode(), wantForm.Encode())
	}
}

func TestClientReturnsTransportError(t *testing.T) {
	wantErr := errors.New("network unavailable")
	httpClient := &http.Client{Transport: roundTripperFunc(func(*http.Request) (*http.Response, error) {
		return nil, wantErr
	})}
	client, err := NewClient(httpClient, testAccessToken, testTargetAccount)
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}

	_, err = client.PayPayout(context.Background(), "request-123")
	if !errors.Is(err, wantErr) {
		t.Fatalf("PayPayout() error = %v, want transport error", err)
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}
