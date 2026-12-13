package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"syscall"

	"golang.org/x/term"
	"nms-middleware/db"
	"nms-middleware/handlers"
)

func runBootstrapAdmin(args []string) error {
	flags := flag.NewFlagSet("bootstrap-admin", flag.ContinueOnError)
	username := flags.String("username", "", "username for the first NMS administrator")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *username == "" {
		return errors.New("usage: nms-middleware bootstrap-admin -username <name>")
	}
	if !term.IsTerminal(syscall.Stdin) {
		return errors.New("bootstrap-admin requires an interactive terminal so the password is not exposed")
	}
	if !term.IsTerminal(syscall.Stdout) {
		return errors.New("bootstrap-admin requires an interactive terminal")
	}

	dsn := os.Getenv("NMS_DB_DSN")
	if dsn == "" {
		dsn = "postgres://postgres@localhost:5432/nms_db?sslmode=disable"
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	database, err := db.InitPool(dsn, logger)
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer database.Close()

	ctx := context.Background()
	if err := db.RunMigrations(ctx, database, logger); err != nil {
		return fmt.Errorf("prepare database: %w", err)
	}
	if err := handlers.SeedRBAC(ctx, database); err != nil {
		return fmt.Errorf("seed roles and permissions: %w", err)
	}

	password, err := readPassword("New administrator password: ")
	if err != nil {
		return err
	}
	confirmation, err := readPassword("Confirm password: ")
	if err != nil {
		return err
	}
	if password != confirmation {
		return errors.New("passwords do not match")
	}
	if err := handlers.BootstrapAdmin(ctx, database, *username, password); err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "Created initial administrator %q. Keep the password in an approved password manager.\n", *username)
	return nil
}

func readPassword(prompt string) (string, error) {
	fmt.Fprint(os.Stdout, prompt)
	password, err := term.ReadPassword(syscall.Stdin)
	fmt.Fprintln(os.Stdout)
	if err != nil {
		return "", fmt.Errorf("read password securely: %w", err)
	}
	return string(password), nil
}
