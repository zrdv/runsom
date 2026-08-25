package yoomoney

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

const yooMoneyRUBCurrencyCode scalarString = "643"

type accountInfoResponse struct {
	Error    string       `json:"error"`
	Balance  *moneyAmount `json:"balance"`
	Currency scalarString `json:"currency"`
}

type prepareResponse struct {
	Status         string      `json:"status"`
	Error          string      `json:"error"`
	RequestID      string      `json:"request_id"`
	ContractAmount moneyAmount `json:"contract_amount"`
}

type payResponse struct {
	Status       string       `json:"status"`
	Error        string       `json:"error"`
	PaymentID    string       `json:"payment_id"`
	CreditAmount moneyAmount  `json:"credit_amount"`
	NextRetry    milliseconds `json:"next_retry"`
}

type moneyAmount struct {
	Kopecks int64
}

type scalarString string

func (s *scalarString) UnmarshalJSON(data []byte) error {
	value, err := jsonScalar(data)
	if err != nil {
		return fmt.Errorf("decode scalar string: %w", err)
	}
	*s = scalarString(value)
	return nil
}

func (a *moneyAmount) UnmarshalJSON(data []byte) error {
	value, err := jsonScalar(data)
	if err != nil {
		return fmt.Errorf("decode money amount: %w", err)
	}

	kopecks, err := parseRubles(value)
	if err != nil {
		return fmt.Errorf("decode money amount: %w", err)
	}
	a.Kopecks = kopecks
	return nil
}

type milliseconds int64

func (m *milliseconds) UnmarshalJSON(data []byte) error {
	value, err := jsonScalar(data)
	if err != nil {
		return fmt.Errorf("decode milliseconds: %w", err)
	}

	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed < 0 {
		return fmt.Errorf("decode milliseconds: invalid value %q", value)
	}
	*m = milliseconds(parsed)
	return nil
}

func (m milliseconds) Duration() time.Duration {
	if int64(m) > math.MaxInt64/int64(time.Millisecond) {
		return 0
	}
	return time.Duration(m) * time.Millisecond
}

func jsonScalar(data []byte) (string, error) {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		return "", errors.New("value is missing")
	}
	if data[0] != '"' {
		return string(data), nil
	}

	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return "", err
	}
	return value, nil
}

func parseRubles(value string) (int64, error) {
	if value == "" || strings.HasPrefix(value, "-") || strings.HasPrefix(value, "+") {
		return 0, fmt.Errorf("invalid amount %q", value)
	}

	parts := strings.Split(value, ".")
	if len(parts) > 2 || parts[0] == "" {
		return 0, fmt.Errorf("invalid amount %q", value)
	}

	rubles, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || rubles > math.MaxInt64/100 {
		return 0, fmt.Errorf("invalid amount %q", value)
	}

	var kopecks int64
	if len(parts) == 2 {
		fraction := parts[1]
		if len(fraction) == 0 || len(fraction) > 2 {
			return 0, fmt.Errorf("invalid amount %q", value)
		}
		if len(fraction) == 1 {
			fraction += "0"
		}
		kopecks, err = strconv.ParseInt(fraction, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid amount %q", value)
		}
	}

	return rubles*100 + kopecks, nil
}

func formatKopecks(kopecks int64) string {
	return fmt.Sprintf("%d.%02d", kopecks/100, kopecks%100)
}
