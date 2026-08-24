package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
)

const (
	databaseURLEnvironment          = "DATABASE_URL"
	databaseHostEnvironment         = "DATABASE_HOST"
	databasePortEnvironment         = "DATABASE_PORT"
	databaseNameEnvironment         = "DATABASE_NAME"
	databaseUserEnvironment         = "DATABASE_USER"
	databasePasswordFileEnvironment = "DATABASE_PASSWORD_FILE"
	databaseSSLModeEnvironment      = "DATABASE_SSLMODE"
)

// LoadDatabaseURL возвращает DATABASE_URL для локального запуска либо
// безопасно собирает его из отдельных production-параметров и файла пароля.
func LoadDatabaseURL() (string, error) {
	if databaseURL := strings.TrimSpace(os.Getenv(databaseURLEnvironment)); databaseURL != "" {
		return databaseURL, nil
	}

	host, err := requiredEnvironment(databaseHostEnvironment)
	if err != nil {
		return "", err
	}
	databaseName, err := requiredEnvironment(databaseNameEnvironment)
	if err != nil {
		return "", err
	}
	user, err := requiredEnvironment(databaseUserEnvironment)
	if err != nil {
		return "", err
	}
	passwordFile, err := requiredEnvironment(databasePasswordFileEnvironment)
	if err != nil {
		return "", err
	}
	password, err := readProtectedSecret(passwordFile)
	if err != nil {
		return "", fmt.Errorf("load database password: %w", err)
	}

	port := strings.TrimSpace(os.Getenv(databasePortEnvironment))
	if port == "" {
		port = "5432"
	}
	sslMode := strings.TrimSpace(os.Getenv(databaseSSLModeEnvironment))
	if sslMode == "" {
		sslMode = "disable"
	}

	databaseURL := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(user, password),
		Host:   net.JoinHostPort(host, port),
		Path:   "/" + databaseName,
	}
	query := databaseURL.Query()
	query.Set("sslmode", sslMode)
	databaseURL.RawQuery = query.Encode()

	return databaseURL.String(), nil
}

func requiredEnvironment(name string) (string, error) {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return "", fmt.Errorf("%s is required when %s is not set", name, databaseURLEnvironment)
	}
	return value, nil
}
