// Command tyse-hugo configures selective Hugo publications, builds validated PDFs
// and serves committed previews. Run tyse-hugo --help for commands and flags.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/npillmayer/hugo-adapter/internal/cli"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	os.Exit(cli.Run(ctx, os.Args, os.Environ(), os.Stdout, os.Stderr))
}
