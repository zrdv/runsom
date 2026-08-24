// Package config загружает конфигурацию процесса из окружения и файлов секретов.
package config

import (
	"fmt"
	"os"
	"strings"
)

const (
	// DefaultYooMoneyAccessTokenFile — локальный путь к токену, создаваемому
	// служебной командой cmd/yoomoney-token.
	DefaultYooMoneyAccessTokenFile = "secrets/yoomoney_access_token"

	yooMoneyAccessTokenFileEnvironment = "YOOMONEY_ACCESS_TOKEN_FILE"
	yooMoneyTargetAccountEnvironment   = "YOOMONEY_TARGET_ACCOUNT"
)

// YooMoney содержит конфигурацию адаптера кошелька ЮMoney.
// AccessToken является секретом: его нельзя логировать или включать в ошибки.
type YooMoney struct {
	AccessToken   string
	TargetAccount string
}

// LoadYooMoney загружает токен из защищённого файла и номер целевого кошелька
// из YOOMONEY_TARGET_ACCOUNT. Путь к файлу задаётся через
// YOOMONEY_ACCESS_TOKEN_FILE; по умолчанию используется каталог secrets проекта.
func LoadYooMoney() (YooMoney, error) {
	tokenFile := strings.TrimSpace(os.Getenv(yooMoneyAccessTokenFileEnvironment))
	if tokenFile == "" {
		tokenFile = DefaultYooMoneyAccessTokenFile
	}

	targetAccount := strings.TrimSpace(os.Getenv(yooMoneyTargetAccountEnvironment))
	if targetAccount == "" {
		return YooMoney{}, fmt.Errorf("%s is required", yooMoneyTargetAccountEnvironment)
	}

	accessToken, err := readProtectedSecret(tokenFile)
	if err != nil {
		return YooMoney{}, fmt.Errorf("load YooMoney access token: %w", err)
	}

	return YooMoney{
		AccessToken:   accessToken,
		TargetAccount: targetAccount,
	}, nil
}
