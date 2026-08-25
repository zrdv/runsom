package application

import (
	"context"
	"errors"
	"fmt"
)

const walletCurrencyRUB = "RUB"

// WalletBalance содержит доступный баланс StorageWallet в минимальных денежных
// единицах. Tracker не получает сведения об OAuth-токене или номере кошелька.
type WalletBalance struct {
	BalanceKopecks int64
	Currency       string
}

// WalletBalanceProvider читает актуальное состояние StorageWallet у внешнего
// провайдера. Конкретный API кошелька остаётся за границей application-слоя.
type WalletBalanceProvider interface {
	GetWalletBalance(context.Context) (WalletBalance, error)
}

// GetWalletBalance возвращает актуальный доступный баланс StorageWallet.
type GetWalletBalance struct {
	provider WalletBalanceProvider
}

// NewGetWalletBalance создаёт сценарий чтения баланса StorageWallet.
func NewGetWalletBalance(provider WalletBalanceProvider) GetWalletBalance {
	return GetWalletBalance{provider: provider}
}

// Execute запрашивает баланс у провайдера и проверяет нормализованный результат.
func (uc GetWalletBalance) Execute(ctx context.Context) (WalletBalance, error) {
	if uc.provider == nil {
		return WalletBalance{}, errors.New("get wallet balance: provider is not configured")
	}

	balance, err := uc.provider.GetWalletBalance(ctx)
	if err != nil {
		return WalletBalance{}, fmt.Errorf("get wallet balance: %w", err)
	}
	if balance.BalanceKopecks < 0 {
		return WalletBalance{}, fmt.Errorf("get wallet balance: negative balance: %d", balance.BalanceKopecks)
	}
	if balance.Currency != walletCurrencyRUB {
		return WalletBalance{}, fmt.Errorf("get wallet balance: unsupported currency %q", balance.Currency)
	}

	return balance, nil
}
