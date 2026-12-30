package main

import (
	"context"
	"fmt"
	"os"

	"github.com/Lucas-Lion/eventbridge/internal/platform/config"
	"github.com/Lucas-Lion/eventbridge/internal/platform/postgres"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: migrate up|down|version")
		os.Exit(2)
	}
	cfg, err := config.LoadDatabase()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	status, err := postgres.Migrate(context.Background(), cfg, os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("version=%d dirty=%t", status.Version, status.Dirty)
	if status.NoChange {
		fmt.Print(" no_change=true")
	}
	fmt.Println()
}
