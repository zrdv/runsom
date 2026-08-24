package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadYooMoney(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "secrets")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatalf("create secret directory: %v", err)
	}
	tokenFile := filepath.Join(directory, "yoomoney_access_token")
	if err := os.WriteFile(tokenFile, []byte("test-access-token\n"), 0o600); err != nil {
		t.Fatalf("write token: %v", err)
	}

	t.Setenv(yooMoneyAccessTokenFileEnvironment, tokenFile)
	t.Setenv(yooMoneyTargetAccountEnvironment, "410010000000000")

	got, err := LoadYooMoney()
	if err != nil {
		t.Fatalf("LoadYooMoney() error = %v", err)
	}
	if got.AccessToken != "test-access-token" {
		t.Errorf("AccessToken = %q, want test token", got.AccessToken)
	}
	if got.TargetAccount != "410010000000000" {
		t.Errorf("TargetAccount = %q, want configured account", got.TargetAccount)
	}
}

func TestLoadYooMoneyRequiresTargetAccount(t *testing.T) {
	t.Setenv(yooMoneyAccessTokenFileEnvironment, filepath.Join(t.TempDir(), "unused"))
	t.Setenv(yooMoneyTargetAccountEnvironment, "")

	_, err := LoadYooMoney()
	if err == nil || !strings.Contains(err.Error(), yooMoneyTargetAccountEnvironment) {
		t.Fatalf("LoadYooMoney() error = %v, want missing target account", err)
	}
}

func TestLoadYooMoneyRejectsInsecureTokenFile(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "secrets")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatalf("create secret directory: %v", err)
	}
	tokenFile := filepath.Join(directory, "yoomoney_access_token")
	if err := os.WriteFile(tokenFile, []byte("test-access-token\n"), 0o644); err != nil {
		t.Fatalf("write token: %v", err)
	}

	t.Setenv(yooMoneyAccessTokenFileEnvironment, tokenFile)
	t.Setenv(yooMoneyTargetAccountEnvironment, "410010000000000")

	_, err := LoadYooMoney()
	if err == nil || !strings.Contains(err.Error(), "0600") {
		t.Fatalf("LoadYooMoney() error = %v, want insecure permissions error", err)
	}
}

func TestLoadYooMoneyRejectsMultilineToken(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "secrets")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatalf("create secret directory: %v", err)
	}
	tokenFile := filepath.Join(directory, "yoomoney_access_token")
	if err := os.WriteFile(tokenFile, []byte("first-line\nsecond-line\n"), 0o600); err != nil {
		t.Fatalf("write token: %v", err)
	}

	t.Setenv(yooMoneyAccessTokenFileEnvironment, tokenFile)
	t.Setenv(yooMoneyTargetAccountEnvironment, "410010000000000")

	_, err := LoadYooMoney()
	if err == nil || !strings.Contains(err.Error(), "more than one line") {
		t.Fatalf("LoadYooMoney() error = %v, want multiline secret error", err)
	}
}
