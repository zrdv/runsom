package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const maxYooMoneyResponseSize = 1 << 20

type yooMoneyClient struct {
	httpClient     *http.Client
	authorizeURL   string
	tokenURL       string
	accountInfoURL string
}

type tokenResponse struct {
	AccessToken string `json:"access_token"`
	Error       string `json:"error"`
}

type accountInfoResponse struct {
	Account string `json:"account"`
	Error   string `json:"error"`
}

func newYooMoneyClient(httpClient *http.Client) *yooMoneyClient {
	return &yooMoneyClient{
		httpClient:     httpClient,
		authorizeURL:   "https://yoomoney.ru/oauth/authorize",
		tokenURL:       "https://yoomoney.ru/oauth/token",
		accountInfoURL: "https://yoomoney.ru/api/account-info",
	}
}

func (c *yooMoneyClient) authorizationURL(clientID string, redirectURI string, scope string) (string, error) {
	endpoint, err := url.Parse(c.authorizeURL)
	if err != nil {
		return "", fmt.Errorf("разобрать OAuth endpoint: %w", err)
	}

	query := endpoint.Query()
	query.Set("client_id", clientID)
	query.Set("response_type", "code")
	query.Set("redirect_uri", redirectURI)
	query.Set("scope", scope)
	endpoint.RawQuery = query.Encode()

	return endpoint.String(), nil
}

func parseAuthorizationCallback(callbackURL string, redirectURI string) (string, error) {
	callback, err := url.ParseRequestURI(callbackURL)
	if err != nil {
		return "", fmt.Errorf("некорректный callback URL: %w", err)
	}
	redirect, err := url.ParseRequestURI(redirectURI)
	if err != nil {
		return "", fmt.Errorf("некорректный redirect URI: %w", err)
	}

	if callback.Scheme != redirect.Scheme || callback.Host != redirect.Host || normalizedPath(callback.Path) != normalizedPath(redirect.Path) {
		return "", errors.New("callback URL не соответствует redirect-uri")
	}

	query := callback.Query()
	if oauthError := query.Get("error"); oauthError != "" {
		description := query.Get("error_description")
		if description == "" {
			return "", fmt.Errorf("ЮMoney отклонили авторизацию: %s", oauthError)
		}

		return "", fmt.Errorf("ЮMoney отклонили авторизацию: %s (%s)", oauthError, description)
	}

	code := query.Get("code")
	if code == "" {
		return "", errors.New("callback URL не содержит authorization code")
	}

	return code, nil
}

func normalizedPath(path string) string {
	if path == "" {
		return "/"
	}

	return path
}

func (c *yooMoneyClient) exchangeCode(ctx context.Context, code string, clientID string, clientSecret []byte, redirectURI string) (string, error) {
	form := url.Values{}
	form.Set("code", code)
	form.Set("client_id", clientID)
	form.Set("client_secret", string(clientSecret))
	form.Set("grant_type", "authorization_code")
	form.Set("redirect_uri", redirectURI)

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("создать запрос токена: %w", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	response, err := c.httpClient.Do(request)
	if err != nil {
		return "", fmt.Errorf("обменять authorization code: %w", err)
	}
	defer response.Body.Close()

	var result tokenResponse
	if err := decodeJSONResponse(response.Body, &result); err != nil {
		return "", fmt.Errorf("прочитать ответ OAuth: %w", err)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		if result.Error != "" {
			return "", fmt.Errorf("OAuth вернул HTTP %d: %s", response.StatusCode, result.Error)
		}

		return "", fmt.Errorf("OAuth вернул HTTP %d", response.StatusCode)
	}
	if result.Error != "" {
		return "", fmt.Errorf("OAuth вернул ошибку: %s", result.Error)
	}
	if result.AccessToken == "" {
		return "", errors.New("OAuth не вернул access_token")
	}

	return result.AccessToken, nil
}

func (c *yooMoneyClient) verifyToken(ctx context.Context, token string) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.accountInfoURL, nil)
	if err != nil {
		return "", fmt.Errorf("создать account-info запрос: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	response, err := c.httpClient.Do(request)
	if err != nil {
		return "", fmt.Errorf("вызвать account-info: %w", err)
	}
	defer response.Body.Close()

	var result accountInfoResponse
	if err := decodeJSONResponse(response.Body, &result); err != nil {
		return "", fmt.Errorf("прочитать ответ account-info: %w", err)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		if result.Error != "" {
			return "", fmt.Errorf("account-info вернул HTTP %d: %s", response.StatusCode, result.Error)
		}

		return "", fmt.Errorf("account-info вернул HTTP %d", response.StatusCode)
	}
	if result.Error != "" {
		return "", fmt.Errorf("account-info вернул ошибку: %s", result.Error)
	}
	if result.Account == "" {
		return "", errors.New("account-info не вернул номер кошелька")
	}

	return result.Account, nil
}

func decodeJSONResponse(reader io.Reader, destination any) error {
	decoder := json.NewDecoder(io.LimitReader(reader, maxYooMoneyResponseSize))
	if err := decoder.Decode(destination); err != nil {
		return err
	}

	return nil
}
