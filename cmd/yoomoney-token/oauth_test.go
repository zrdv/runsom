package main

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestAuthorizationURL(t *testing.T) {
	client := newYooMoneyClient(http.DefaultClient)
	rawURL, err := client.authorizationURL("client-id", "https://terminalka.org", "account-info operation-history")
	if err != nil {
		t.Fatalf("authorizationURL() error = %v", err)
	}

	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse authorization URL: %v", err)
	}
	if parsed.Scheme != "https" || parsed.Host != "yoomoney.ru" || parsed.Path != "/oauth/authorize" {
		t.Fatalf("authorization endpoint = %s, want YooMoney OAuth endpoint", parsed)
	}

	want := url.Values{
		"client_id":     {"client-id"},
		"response_type": {"code"},
		"redirect_uri":  {"https://terminalka.org"},
		"scope":         {"account-info operation-history"},
	}
	if got := parsed.Query().Encode(); got != want.Encode() {
		t.Fatalf("authorization query = %q, want %q", got, want.Encode())
	}
}

func TestParseAuthorizationCallback(t *testing.T) {
	tests := []struct {
		name        string
		callbackURL string
		redirectURI string
		wantCode    string
		wantError   string
	}{
		{
			name:        "code on root path",
			callbackURL: "https://terminalka.org/?code=temporary-code",
			redirectURI: "https://terminalka.org",
			wantCode:    "temporary-code",
		},
		{
			name:        "code on explicit callback path",
			callbackURL: "https://terminalka.org/oauth/callback?code=temporary-code",
			redirectURI: "https://terminalka.org/oauth/callback",
			wantCode:    "temporary-code",
		},
		{
			name:        "OAuth rejection",
			callbackURL: "https://terminalka.org/?error=access_denied&error_description=denied",
			redirectURI: "https://terminalka.org",
			wantError:   "access_denied",
		},
		{
			name:        "wrong host",
			callbackURL: "https://example.com/?code=temporary-code",
			redirectURI: "https://terminalka.org",
			wantError:   "не соответствует",
		},
		{
			name:        "missing code",
			callbackURL: "https://terminalka.org/",
			redirectURI: "https://terminalka.org",
			wantError:   "не содержит",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, err := parseAuthorizationCallback(tt.callbackURL, tt.redirectURI)
			if tt.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantError) {
					t.Fatalf("parseAuthorizationCallback() error = %v, want containing %q", err, tt.wantError)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseAuthorizationCallback() error = %v", err)
			}
			if code != tt.wantCode {
				t.Fatalf("code = %q, want %q", code, tt.wantCode)
			}
		})
	}
}
