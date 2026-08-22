package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/term"
)

const (
	defaultRedirectURI = "https://terminalka.org"
	defaultOutputPath  = "secrets/yoomoney_access_token"
	defaultDailyLimit  = int64(5000)
)

type config struct {
	RedirectURI string
	OutputPath  string
	DailyLimit  int64
	Force       bool
}

type prompts struct {
	reader     *bufio.Reader
	writer     io.Writer
	readSecret func() ([]byte, error)
}

func main() {
	cfg, err := parseConfig(os.Args[1:], os.Stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}

		fmt.Fprintf(os.Stderr, "Ошибка параметров: %v\n", err)
		os.Exit(2)
	}

	httpClient := &http.Client{Timeout: 20 * time.Second}
	prompt := prompts{
		reader: bufio.NewReader(os.Stdin),
		writer: os.Stdout,
		readSecret: func() ([]byte, error) {
			if !term.IsTerminal(int(os.Stdin.Fd())) {
				return nil, errors.New("скрытый ввод client_secret доступен только в интерактивном терминале")
			}

			return term.ReadPassword(int(os.Stdin.Fd()))
		},
	}

	client := newYooMoneyClient(httpClient)
	if err := run(context.Background(), cfg, prompt, client); err != nil {
		fmt.Fprintf(os.Stderr, "Не удалось получить токен: %v\n", err)
		os.Exit(1)
	}
}

func parseConfig(args []string, stderr io.Writer) (config, error) {
	cfg := config{}
	flags := flag.NewFlagSet("yoomoney-token", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&cfg.RedirectURI, "redirect-uri", defaultRedirectURI, "Redirect URI, указанный при регистрации приложения")
	flags.StringVar(&cfg.OutputPath, "output", defaultOutputPath, "файл для access token")
	flags.Int64Var(&cfg.DailyLimit, "daily-limit", defaultDailyLimit, "суточный лимит переводов в рублях")
	flags.BoolVar(&cfg.Force, "force", false, "атомарно заменить существующий файл токена")
	flags.Usage = func() {
		fmt.Fprintf(flags.Output(), "Использование: go run ./cmd/yoomoney-token [параметры]\n\n")
		flags.PrintDefaults()
	}

	if err := flags.Parse(args); err != nil {
		return config{}, err
	}
	if flags.NArg() != 0 {
		return config{}, fmt.Errorf("неожиданные позиционные аргументы: %s", strings.Join(flags.Args(), " "))
	}
	if err := validateRedirectURI(cfg.RedirectURI); err != nil {
		return config{}, err
	}
	if strings.TrimSpace(cfg.OutputPath) == "" {
		return config{}, errors.New("output не должен быть пустым")
	}
	if cfg.DailyLimit <= 0 {
		return config{}, errors.New("daily-limit должен быть больше нуля")
	}

	return cfg, nil
}

func run(ctx context.Context, cfg config, prompt prompts, client *yooMoneyClient) error {
	secureDefaultParent := cfg.OutputPath == defaultOutputPath
	if err := prepareTokenOutput(cfg.OutputPath, cfg.Force, secureDefaultParent); err != nil {
		return err
	}

	clientID, err := prompt.line("client_id: ")
	if err != nil {
		return err
	}
	if clientID == "" {
		return errors.New("client_id не должен быть пустым")
	}

	recipient, err := prompt.line("Номер кошелька-получателя: ")
	if err != nil {
		return err
	}
	if err := validateRecipientAccount(recipient); err != nil {
		return err
	}

	scope := buildScope(recipient, cfg.DailyLimit)
	fmt.Fprintf(prompt.writer, "\nБудут запрошены права:\n%s\n\n", scope)

	confirmed, err := prompt.confirm("Продолжить OAuth-авторизацию? [y/N]: ")
	if err != nil {
		return err
	}
	if !confirmed {
		return errors.New("авторизация отменена")
	}

	fmt.Fprint(prompt.writer, "client_secret (ввод скрыт): ")
	clientSecret, err := prompt.readSecret()
	fmt.Fprintln(prompt.writer)
	if err != nil {
		return fmt.Errorf("прочитать client_secret: %w", err)
	}
	defer clear(clientSecret)
	if len(clientSecret) == 0 {
		return errors.New("client_secret не должен быть пустым")
	}

	authorizationURL, err := client.authorizationURL(clientID, cfg.RedirectURI, scope)
	if err != nil {
		return err
	}

	fmt.Fprintf(prompt.writer, "\n1. Откройте ссылку в обычном браузере и подтвердите доступ:\n\n%s\n\n", authorizationURL)
	fmt.Fprintln(prompt.writer, "2. После перенаправления скопируйте полный URL из адресной строки.")
	callbackURL, err := prompt.line("Callback URL: ")
	if err != nil {
		return err
	}

	code, err := parseAuthorizationCallback(callbackURL, cfg.RedirectURI)
	if err != nil {
		return err
	}

	token, err := client.exchangeCode(ctx, code, clientID, clientSecret, cfg.RedirectURI)
	if err != nil {
		return err
	}

	account, err := client.verifyToken(ctx, token)
	if err != nil {
		return fmt.Errorf("проверить выданный токен: %w", err)
	}
	if account == recipient {
		return errors.New("кошелек-источник совпадает с кошельком-получателем; токен не сохранен")
	}

	if err := writeTokenAtomically(cfg.OutputPath, token); err != nil {
		return err
	}

	fmt.Fprintf(prompt.writer, "\nТокен проверен для кошелька %s и сохранен в %s с правами 0600.\n", maskAccount(account), cfg.OutputPath)
	return nil
}

func (p prompts) line(message string) (string, error) {
	fmt.Fprint(p.writer, message)
	value, err := p.reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("прочитать ввод: %w", err)
	}
	if errors.Is(err, io.EOF) && value == "" {
		return "", errors.New("ввод завершен")
	}

	return strings.TrimSpace(value), nil
}

func (p prompts) confirm(message string) (bool, error) {
	answer, err := p.line(message)
	if err != nil {
		return false, err
	}

	switch strings.ToLower(answer) {
	case "y", "yes", "д", "да":
		return true, nil
	default:
		return false, nil
	}
}

func validateRedirectURI(rawURI string) error {
	parsed, err := url.ParseRequestURI(rawURI)
	if err != nil {
		return fmt.Errorf("некорректный redirect-uri: %w", err)
	}
	if parsed.Scheme != "https" || parsed.Host == "" {
		return errors.New("redirect-uri должен быть абсолютным HTTPS URL")
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return errors.New("redirect-uri не должен содержать query или fragment")
	}

	return nil
}

func validateRecipientAccount(account string) error {
	if account == "" {
		return errors.New("номер кошелька-получателя не должен быть пустым")
	}
	for _, character := range account {
		if character < '0' || character > '9' {
			return errors.New("номер кошелька-получателя должен содержать только цифры")
		}
	}

	return nil
}

func buildScope(recipient string, dailyLimit int64) string {
	return strings.Join([]string{
		"account-info",
		"operation-history",
		"operation-details",
		`payment.to-account("` + recipient + `").limit(1,` + strconv.FormatInt(dailyLimit, 10) + `)`,
	}, " ")
}

func maskAccount(account string) string {
	if len(account) <= 4 {
		return account
	}

	return strings.Repeat("*", len(account)-4) + account[len(account)-4:]
}
