// Command runsom-migrate применяет SQL-миграции перед запуском Backend.
package main

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/zrdv/runsom/internal/config"
)

const gooseExecutable = "/usr/local/bin/goose"

func main() {
	databaseURL, err := config.LoadDatabaseURL()
	if err != nil {
		fmt.Fprintf(os.Stderr, "load database configuration: %v\n", err)
		os.Exit(1)
	}

	arguments := os.Args[1:]
	if len(arguments) == 0 {
		arguments = []string{"up"}
	}

	command := exec.Command(gooseExecutable, arguments...)
	command.Env = append(os.Environ(), "GOOSE_DRIVER=postgres", "GOOSE_DBSTRING="+databaseURL, "GOOSE_MIGRATION_DIR=/migrations", "NO_COLOR=1")
	command.Stdin = os.Stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr

	if err := command.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "run database migrations: %v\n", err)
		os.Exit(1)
	}
}
