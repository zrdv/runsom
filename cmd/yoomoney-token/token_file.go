package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func prepareTokenOutput(path string, force bool, secureParent bool) error {
	directory := filepath.Dir(path)
	info, err := os.Stat(directory)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if err := os.MkdirAll(directory, 0o700); err != nil {
			return fmt.Errorf("создать каталог токена: %w", err)
		}
	case err != nil:
		return fmt.Errorf("проверить каталог токена: %w", err)
	case !info.IsDir():
		return fmt.Errorf("путь каталога токена %s не является каталогом", directory)
	case secureParent:
		if err := os.Chmod(directory, 0o700); err != nil {
			return fmt.Errorf("защитить каталог токена: %w", err)
		}
	}

	info, err = os.Lstat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("проверить существующий файл токена: %w", err)
	case info.IsDir():
		return fmt.Errorf("путь токена %s является каталогом", path)
	case !force:
		return fmt.Errorf("файл токена %s уже существует; для ротации повторите команду с -force", path)
	default:
		return nil
	}
}

func writeTokenAtomically(path string, token string) (returnErr error) {
	if strings.TrimSpace(token) == "" {
		return errors.New("нельзя сохранить пустой токен")
	}
	if strings.ContainsAny(token, "\r\n") {
		return errors.New("токен содержит недопустимый перевод строки")
	}

	directory := filepath.Dir(path)
	temporaryFile, err := os.CreateTemp(directory, ".yoomoney-token-*")
	if err != nil {
		return fmt.Errorf("создать временный файл токена: %w", err)
	}
	temporaryPath := temporaryFile.Name()
	defer func() {
		if err := os.Remove(temporaryPath); err != nil && !errors.Is(err, os.ErrNotExist) && returnErr == nil {
			returnErr = fmt.Errorf("удалить временный файл токена: %w", err)
		}
	}()

	if err := temporaryFile.Chmod(0o600); err != nil {
		temporaryFile.Close()
		return fmt.Errorf("установить права временного файла токена: %w", err)
	}
	if _, err := temporaryFile.WriteString(token + "\n"); err != nil {
		temporaryFile.Close()
		return fmt.Errorf("записать временный файл токена: %w", err)
	}
	if err := temporaryFile.Sync(); err != nil {
		temporaryFile.Close()
		return fmt.Errorf("синхронизировать временный файл токена: %w", err)
	}
	if err := temporaryFile.Close(); err != nil {
		return fmt.Errorf("закрыть временный файл токена: %w", err)
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return fmt.Errorf("атомарно сохранить файл токена: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return fmt.Errorf("защитить файл токена: %w", err)
	}

	return nil
}
