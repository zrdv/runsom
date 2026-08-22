package main

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildScope(t *testing.T) {
	got := buildScope("410011234567890", 5000)
	want := `account-info operation-history operation-details payment.to-account("410011234567890").limit(1,5000)`

	if got != want {
		t.Fatalf("scope = %q, want %q", got, want)
	}
}

func TestValidateRecipientAccount(t *testing.T) {
	for _, account := range []string{"", "wallet", "41001 123"} {
		t.Run(account, func(t *testing.T) {
			if err := validateRecipientAccount(account); err == nil {
				t.Fatalf("validateRecipientAccount(%q) succeeded, want error", account)
			}
		})
	}

	if err := validateRecipientAccount("410011234567890"); err != nil {
		t.Fatalf("validateRecipientAccount() error = %v", err)
	}
}

func TestRunObtainsVerifiesAndStoresToken(t *testing.T) {
	const (
		clientID      = "test-client-id"
		clientSecret  = "test-client-secret"
		recipient     = "410011111111111"
		sourceAccount = "410022222222222"
		accessToken   = "test-access-token"
		code          = "test-authorization-code"
		redirectURI   = "https://terminalka.org"
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth/token":
			if r.Method != http.MethodPost {
				t.Errorf("token method = %s, want POST", r.Method)
			}
			if err := r.ParseForm(); err != nil {
				t.Fatalf("parse token form: %v", err)
			}

			wantForm := url.Values{
				"code":          {code},
				"client_id":     {clientID},
				"client_secret": {clientSecret},
				"grant_type":    {"authorization_code"},
				"redirect_uri":  {redirectURI},
			}
			if r.Form.Encode() != wantForm.Encode() {
				t.Errorf("token form = %q, want %q", r.Form.Encode(), wantForm.Encode())
			}

			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"access_token":"`+accessToken+`"}`)
		case "/api/account-info":
			if got := r.Header.Get("Authorization"); got != "Bearer "+accessToken {
				t.Errorf("Authorization = %q, want bearer token", got)
			}

			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"account":"`+sourceAccount+`"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	outputPath := filepath.Join(t.TempDir(), "secrets", "access_token")
	cfg := config{RedirectURI: redirectURI, OutputPath: outputPath, DailyLimit: 5000}
	input := strings.Join([]string{
		clientID,
		recipient,
		"y",
		redirectURI + "/?code=" + code,
		"",
	}, "\n")
	var output bytes.Buffer
	prompt := prompts{
		reader: bufio.NewReader(strings.NewReader(input)),
		writer: &output,
		readSecret: func() ([]byte, error) {
			return []byte(clientSecret), nil
		},
	}
	client := &yooMoneyClient{
		httpClient:     server.Client(),
		authorizeURL:   server.URL + "/oauth/authorize",
		tokenURL:       server.URL + "/oauth/token",
		accountInfoURL: server.URL + "/api/account-info",
	}

	if err := run(context.Background(), cfg, prompt, client); err != nil {
		t.Fatalf("run() error = %v", err)
	}

	data, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("read token file: %v", err)
	}
	if got, want := string(data), accessToken+"\n"; got != want {
		t.Fatalf("token file = %q, want %q", got, want)
	}
	if strings.Contains(output.String(), accessToken) {
		t.Fatal("command output contains access token")
	}
	if strings.Contains(output.String(), clientSecret) {
		t.Fatal("command output contains client secret")
	}
}

func TestRunDoesNotAuthorizeWhenTokenFileExists(t *testing.T) {
	outputPath := filepath.Join(t.TempDir(), "access_token")
	if err := os.WriteFile(outputPath, []byte("old-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	prompt := prompts{
		reader: bufio.NewReader(strings.NewReader("")),
		writer: io.Discard,
		readSecret: func() ([]byte, error) {
			t.Fatal("readSecret called")
			return nil, nil
		},
	}

	err := run(context.Background(), config{RedirectURI: defaultRedirectURI, OutputPath: outputPath, DailyLimit: 5000}, prompt, newYooMoneyClient(http.DefaultClient))
	if err == nil || !strings.Contains(err.Error(), "-force") {
		t.Fatalf("run() error = %v, want existing file error", err)
	}
}
