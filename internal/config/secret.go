package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const dockerSecretsDirectory = "/run/secrets"

func readProtectedSecret(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", fmt.Errorf("inspect secret file %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("secret file %q is not a regular file", path)
	}

	// Обычные локальные файлы обязаны быть закрыты правами 0600/0700.
	// Docker Compose монтирует разрешённый конкретному сервису secret в
	// /run/secrets только для чтения, но внутри контейнера показывает mode 0444.
	// В этом каталоге границей доступа служит сам контейнер, поэтому проверка
	// host-прав здесь намеренно не применяется.
	if filepath.Clean(filepath.Dir(path)) != dockerSecretsDirectory {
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
