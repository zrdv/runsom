// Package config загружает конфигурацию процесса из окружения и файлов секретов.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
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

func readProtectedSecret(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", fmt.Errorf("inspect secret file %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("secret file %q is not a regular file", path)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("secret file %q is accessible by group or others; expected permissions 0600 or stricter", path)
	}

	directoryInfo, err := os.Stat(filepath.Dir(path))
	if err != nil {
		return "", fmt.Errorf("inspect secret directory %q: %w", filepath.Dir(path), err)
	}
	if directoryInfo.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("secret directory %q is accessible by group or others; expected permissions 0700 or stricter", filepath.Dir(path))
	}

	contents, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read secret file %q: %w", path, err)
	}

	secret := strings.TrimSpace(string(contents))
	if secret == "" {
		return "", errors.New("secret file is empty")
	}
	if strings.ContainsAny(secret, "\r\n") {
		return "", errors.New("secret file contains more than one line")
	}

	return secret, nil
}
