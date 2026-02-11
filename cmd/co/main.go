package main

import (
	"fmt"
	"os"

	"github.com/christopher/co/coordinator"
	"github.com/christopher/co/internal/cli"
	"github.com/christopher/co/internal/git"
	"github.com/christopher/co/internal/storage"
)

func main() {
	store, err := initStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	opener := git.NewGoGitOpener()
	coord := coordinator.New(store, opener)
	app := &cli.App{Coord: coord}

	if err := cli.NewRootCmd(app).Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func initStore() (*storage.Store, error) {
	if coHome := os.Getenv("CO_HOME"); coHome != "" {
		return storage.NewStore(coHome), nil
	}
	return storage.DefaultStore()
}
