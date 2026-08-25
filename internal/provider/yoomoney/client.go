// Package yoomoney implements payouts through YooMoney Wallet API.
package yoomoney

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/application"
	"github.com/zrdv/runsom/internal/domain"
)

const (
	accountInfoURL    = "https://yoomoney.ru/api/account-info"
	requestPaymentURL = "https://yoomoney.ru/api/request-payment"
	processPaymentURL = "https://yoomoney.ru/api/process-payment"
	maxResponseSize   = 1 << 20
)

var terminalPreparationErrors = map[string]struct{}{
	"illegal_params":           {},
	"illegal_param_label":      {},
	"illegal_param_to":         {},
	"illegal_param_amount":     {},
	"illegal_param_amount_due": {},
	"illegal_param_comment":    {},
	"illegal_param_message":    {},
	"payment_refused":          {},
	"payee_not_found":          {},
	"authorization_reject":     {},
	"limit_exceeded":           {},
	"account_blocked":          {},
	"account_closed":           {},
	"ext_action_required":      {},
}

// Client выполняет отдельные шаги выплаты через YooMoney Wallet API.
// Управление повторами и хранение состояния остаются в application.ProcessPayout.
type Client struct {
	httpClient        *http.Client
	accessToken       string
	targetAccount     string
	accountInfoURL    string
	requestPaymentURL string
	processPaymentURL string
}

var (
	_ application.PayoutProvider        = (*Client)(nil)
	_ application.WalletBalanceProvider = (*Client)(nil)
)

// NewClient создаёт адаптер для одного заранее заданного целевого кошелька.
func NewClient(httpClient *http.Client, accessToken string, targetAccount string) (*Client, error) {
	if httpClient == nil {
		return nil, errors.New("create YooMoney client: HTTP client is nil")
	}
	if strings.TrimSpace(accessToken) == "" {
		return nil, errors.New("create YooMoney client: access token is empty")
	}
	if strings.TrimSpace(targetAccount) == "" {
		return nil, errors.New("create YooMoney client: target account is empty")
	}

	return &Client{
		httpClient:        httpClient,
		accessToken:       accessToken,
		targetAccount:     targetAccount,
		accountInfoURL:    accountInfoURL,
		requestPaymentURL: requestPaymentURL,
		processPaymentURL: processPaymentURL,
	}, nil
}

// GetWalletBalance получает актуальный баланс авторизованного StorageWallet.
// Номер кошелька определяется OAuth-токеном и не передаётся отдельным параметром.
func (c *Client) GetWalletBalance(ctx context.Context) (application.WalletBalance, error) {
	var response accountInfoResponse
	if err := c.postForm(ctx, c.accountInfoURL, url.Values{}, &response); err != nil {
		return application.WalletBalance{}, fmt.Errorf("get YooMoney wallet balance: %w", err)
	}
	if response.Error != "" {
		return application.WalletBalance{}, fmt.Errorf("get YooMoney wallet balance: provider error %q", response.Error)
	}
	if response.Balance == nil {
		return application.WalletBalance{}, errors.New("get YooMoney wallet balance: balance is missing")
	}
	if response.Currency != yooMoneyRUBCurrencyCode {
		return application.WalletBalance{}, fmt.Errorf("get YooMoney wallet balance: unsupported currency %q", response.Currency)
	}

	return application.WalletBalance{
		BalanceKopecks: response.Balance.Kopecks,
		Currency:       "RUB",
	}, nil
}

// PreparePayout проверяет параметры выплаты и создаёт request_id в ЮMoney.
// Этот вызов ещё не списывает деньги.
func (c *Client) PreparePayout(ctx context.Context, activityID uuid.UUID, amountKopecks int64) (application.PreparePayoutResult, error) {
	if amountKopecks <= 0 {
		return application.PreparePayoutResult{}, fmt.Errorf("prepare YooMoney payout: amount must be positive: %d", amountKopecks)
	}

	form := url.Values{}
	form.Set("pattern_id", "p2p")
	form.Set("to", c.targetAccount)
	form.Set("amount_due", formatKopecks(amountKopecks))
	form.Set("comment", "Runsom: награда за активность "+activityID.String())
	form.Set("message", "Runsom: награда за активность")
	form.Set("label", activityID.String())

	var response prepareResponse
	if err := c.postForm(ctx, c.requestPaymentURL, form, &response); err != nil {
		return application.PreparePayoutResult{}, fmt.Errorf("prepare YooMoney payout: %w", err)
	}

	switch response.Status {
	case "success":
		return application.PreparePayoutResult{
			Status:                application.PreparePayoutStatusSuccess,
			RequestID:             response.RequestID,
			ContractAmountKopecks: response.ContractAmount.Kopecks,
		}, nil
	case "refused":
		failureReason, retryable := normalizePreparationError(response.Error)
		return application.PreparePayoutResult{
			Status:            application.PreparePayoutStatusRefused,
			FailureReason:     failureReason,
			ProviderErrorCode: response.Error,
			Retryable:         retryable,
		}, nil
	default:
		return application.PreparePayoutResult{
			Status:            application.PreparePayoutStatusRefused,
			ProviderErrorCode: response.Error,
			Retryable:         true,
		}, nil
	}
}

// PayPayout подтверждает ранее подготовленную выплату с тем же request_id.
// Повтор этого метода с прежним request_id безопасно уточняет состояние платежа.
func (c *Client) PayPayout(ctx context.Context, requestID string) (application.PayPayoutResult, error) {
	if strings.TrimSpace(requestID) == "" {
		return application.PayPayoutResult{}, errors.New("pay YooMoney payout: request ID is empty")
	}

	form := url.Values{}
	form.Set("request_id", requestID)
	form.Set("money_source", "wallet")

	var response payResponse
	if err := c.postForm(ctx, c.processPaymentURL, form, &response); err != nil {
		return application.PayPayoutResult{}, fmt.Errorf("pay YooMoney payout: %w", err)
	}

	switch response.Status {
	case "success":
		return application.PayPayoutResult{
			Status:                application.PayPayoutStatusSuccess,
			PaymentID:             response.PaymentID,
			CreditedAmountKopecks: response.CreditAmount.Kopecks,
		}, nil
	case "refused":
		return application.PayPayoutResult{
			Status:            application.PayPayoutStatusRefused,
			FailureReason:     normalizeTerminalFailure(response.Error),
			ProviderErrorCode: response.Error,
		}, nil
	case "in_progress":
		return application.PayPayoutResult{
			Status:     application.PayPayoutStatusInProgress,
			RetryAfter: response.NextRetry.Duration(),
		}, nil
	default:
		return application.PayPayoutResult{
			Status:     application.PayPayoutStatusUnknown,
			RetryAfter: response.NextRetry.Duration(),
		}, nil
	}
}

func (c *Client) postForm(ctx context.Context, endpoint string, form url.Values, target any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+c.accessToken)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	response, err := c.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("send request: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("unexpected HTTP status %d", response.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseSize+1))
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if len(body) > maxResponseSize {
		return fmt.Errorf("response exceeds %d bytes", maxResponseSize)
	}

	decoder := json.NewDecoder(bytes.NewReader(body))
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("decode JSON response: %w", err)
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return errors.New("decode JSON response: trailing data")
	}

	return nil
}

func normalizePreparationError(providerCode string) (domain.PayoutFailureReason, bool) {
	if providerCode == "not_enough_funds" {
		return domain.PayoutFailureInsufficientFunds, false
	}
	if _, terminal := terminalPreparationErrors[providerCode]; terminal {
		return domain.PayoutFailureProviderRefused, false
	}
	return "", true
}

func normalizeTerminalFailure(providerCode string) domain.PayoutFailureReason {
	if providerCode == "not_enough_funds" {
		return domain.PayoutFailureInsufficientFunds
	}
	if providerCode == "" {
		return ""
	}
	return domain.PayoutFailureProviderRefused
}
