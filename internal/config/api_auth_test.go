package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadAPIBearerToken(t *testing.T) {
	token := strings.Repeat("a", minimumAPIBearerTokenLength)
	tokenFile := writeTestSecret(t, "runsom_api_token", token+"\n")
	t.Setenv(apiBearerTokenFileEnvironment, tokenFile)

	got, err := LoadAPIBearerToken()
	if err != nil {
		t.Fatalf("LoadAPIBearerToken() error = %v", err)
	}
	if got != token {
		t.Errorf("token = %q, want configured token", got)
	}
}

func TestLoadAPIBearerTokenRejectsWeakOrInvalidToken(t *testing.T) {
	tests := []struct {
		name      string
		token     string
		wantError string
	}{
		{name: "too short", token: "short", wantError: "at least 32"},
		{name: "contains whitespace", token: strings.Repeat("a", 16) + " " + strings.Repeat("a", 16), wantError: "RFC 6750"},
		{name: "contains colon", token: strings.Repeat("a", 31) + ":", wantError: "RFC 6750"},
		{name: "contains non-trailing padding", token: strings.Repeat("a", 16) + "=" + strings.Repeat("a", 16), wantError: "RFC 6750"},
		{name: "contains only padding", token: strings.Repeat("=", 32), wantError: "RFC 6750"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokenFile := writeTestSecret(t, "runsom_api_token", tt.token)
			t.Setenv(apiBearerTokenFileEnvironment, tokenFile)

			_, err := LoadAPIBearerToken()
			if err == nil || !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("LoadAPIBearerToken() error = %v, want %q", err, tt.wantError)
			}
		})
	}
}

func writeTestSecret(t *testing.T, name string, contents string) string {
	t.Helper()
	directory := filepath.Join(t.TempDir(), "secrets")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatalf("create secret directory: %v", err)
	}
	path := filepath.Join(directory, name)
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("write secret: %v", err)
	}
	return path
}
