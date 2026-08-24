package config

import (
	"fmt"
	"os"
	"strings"
)

const (
	// DefaultAPIBearerTokenFile — локальный путь к токену Tracker API.
	DefaultAPIBearerTokenFile = "secrets/runsom_api_token"

	apiBearerTokenFileEnvironment = "RUNSOM_API_TOKEN_FILE"
	minimumAPIBearerTokenLength   = 32
)

// LoadAPIBearerToken загружает обязательный Bearer-токен Tracker API из
// защищённого файла. В окружении хранится только путь к секрету.
func LoadAPIBearerToken() (string, error) {
	tokenFile := strings.TrimSpace(os.Getenv(apiBearerTokenFileEnvironment))
	if tokenFile == "" {
		tokenFile = DefaultAPIBearerTokenFile
	}

	token, err := readProtectedSecret(tokenFile)
	if err != nil {
		return "", fmt.Errorf("load API bearer token: %w", err)
	}
	if len(token) < minimumAPIBearerTokenLength {
		return "", fmt.Errorf("API bearer token must contain at least %d characters", minimumAPIBearerTokenLength)
	}
	if !isBearerToken(token) {
		return "", fmt.Errorf("API bearer token contains characters forbidden by RFC 6750")
	}

	return token, nil
}

func isBearerToken(token string) bool {
	paddingStarted := false
	hasValue := false
	for _, character := range token {
		if character == '=' {
			if !hasValue {
				return false
			}
			paddingStarted = true
			continue
		}
		allowed := character >= 'a' && character <= 'z' ||
			character >= 'A' && character <= 'Z' ||
			character >= '0' && character <= '9' ||
			strings.ContainsRune("-._~+/", character)
		if paddingStarted || !allowed {
			return false
		}
		hasValue = true
	}
	return hasValue
}
