package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrepareAndWriteToken(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "secrets")
	path := filepath.Join(directory, "access_token")

	if err := prepareTokenOutput(path, false, true); err != nil {
		t.Fatalf("prepareTokenOutput() error = %v", err)
	}
	if err := writeTokenAtomically(path, "secret-token"); err != nil {
		t.Fatalf("writeTokenAtomically() error = %v", err)
	}

	directoryInfo, err := os.Stat(directory)
	if err != nil {
		t.Fatal(err)
	}
	if got := directoryInfo.Mode().Perm(); got != 0o700 {
		t.Fatalf("directory mode = %o, want 700", got)
	}

	fileInfo, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := fileInfo.Mode().Perm(); got != 0o600 {
		t.Fatalf("file mode = %o, want 600", got)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(data), "secret-token\n"; got != want {
		t.Fatalf("token file = %q, want %q", got, want)
	}
}

func TestPrepareTokenOutputRequiresForceForExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "access_token")
	if err := os.WriteFile(path, []byte("old-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := prepareTokenOutput(path, false, false); err == nil || !strings.Contains(err.Error(), "-force") {
		t.Fatalf("prepareTokenOutput() error = %v, want -force error", err)
	}
	if err := prepareTokenOutput(path, true, false); err != nil {
		t.Fatalf("prepareTokenOutput(force) error = %v", err)
	}
}

func TestWriteTokenAtomicallyRejectsInvalidToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "access_token")

	for _, token := range []string{"", "token\nsecond-line"} {
		if err := writeTokenAtomically(path, token); err == nil {
			t.Fatalf("writeTokenAtomically(%q) succeeded, want error", token)
		}
	}
}
