package application

import (
	"context"
	"errors"
	"testing"
)

type fakeWalletBalanceProvider struct {
	balance WalletBalance
	err     error
}

func (provider fakeWalletBalanceProvider) GetWalletBalance(context.Context) (WalletBalance, error) {
	return provider.balance, provider.err
}

func TestGetWalletBalance(t *testing.T) {
	want := WalletBalance{BalanceKopecks: 25000, Currency: "RUB"}
	got, err := NewGetWalletBalance(fakeWalletBalanceProvider{balance: want}).Execute(context.Background())
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got != want {
		t.Errorf("Execute() = %+v, want %+v", got, want)
	}
}

func TestGetWalletBalanceWrapsProviderError(t *testing.T) {
	wantErr := errors.New("provider unavailable")
	_, err := NewGetWalletBalance(fakeWalletBalanceProvider{err: wantErr}).Execute(context.Background())
	if !errors.Is(err, wantErr) {
		t.Fatalf("Execute() error = %v, want wrapped provider error", err)
	}
}

func TestGetWalletBalanceRejectsInvalidProviderResult(t *testing.T) {
	tests := []struct {
		name    string
		balance WalletBalance
	}{
		{name: "negative balance", balance: WalletBalance{BalanceKopecks: -1, Currency: "RUB"}},
		{name: "unsupported currency", balance: WalletBalance{BalanceKopecks: 100, Currency: "USD"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewGetWalletBalance(fakeWalletBalanceProvider{balance: tt.balance}).Execute(context.Background())
			if err == nil {
				t.Fatal("Execute() error = nil, want validation error")
			}
		})
	}
}

func TestGetWalletBalanceRequiresProvider(t *testing.T) {
	_, err := NewGetWalletBalance(nil).Execute(context.Background())
	if err == nil {
		t.Fatal("Execute() error = nil, want configuration error")
	}
}
