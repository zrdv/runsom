package config

import (
	"net/url"
	"testing"
)

func TestLoadDatabaseURLUsesExplicitURL(t *testing.T) {
	want := "postgres://runsom:local@localhost:5432/runsom?sslmode=disable"
	t.Setenv(databaseURLEnvironment, want)

	got, err := LoadDatabaseURL()
	if err != nil {
		t.Fatalf("LoadDatabaseURL() error = %v", err)
	}
	if got != want {
		t.Errorf("URL = %q, want %q", got, want)
	}
}

func TestLoadDatabaseURLBuildsURLFromSecret(t *testing.T) {
	t.Setenv(databaseURLEnvironment, "")
	t.Setenv(databaseHostEnvironment, "postgres")
	t.Setenv(databasePortEnvironment, "5433")
	t.Setenv(databaseNameEnvironment, "runsom")
	t.Setenv(databaseUserEnvironment, "runsom")
	t.Setenv(databasePasswordFileEnvironment, writeTestSecret(t, "postgres_password", "p@ss/word"))
	t.Setenv(databaseSSLModeEnvironment, "require")

	got, err := LoadDatabaseURL()
	if err != nil {
		t.Fatalf("LoadDatabaseURL() error = %v", err)
	}
	parsed, err := url.Parse(got)
	if err != nil {
		t.Fatalf("parse URL: %v", err)
	}
	if parsed.Host != "postgres:5433" {
		t.Errorf("host = %q, want postgres:5433", parsed.Host)
	}
	if parsed.Path != "/runsom" {
		t.Errorf("path = %q, want /runsom", parsed.Path)
	}
	if parsed.User.Username() != "runsom" {
		t.Errorf("user = %q, want runsom", parsed.User.Username())
	}
	password, passwordSet := parsed.User.Password()
	if !passwordSet || password != "p@ss/word" {
		t.Errorf("password = %q, set = %t; want configured password", password, passwordSet)
	}
	if parsed.Query().Get("sslmode") != "require" {
		t.Errorf("sslmode = %q, want require", parsed.Query().Get("sslmode"))
	}
}

func TestLoadDatabaseURLRequiresProductionParameters(t *testing.T) {
	t.Setenv(databaseURLEnvironment, "")
	t.Setenv(databaseHostEnvironment, "")

	_, err := LoadDatabaseURL()
	if err == nil {
		t.Fatal("LoadDatabaseURL() error = nil, want missing host error")
	}
}
