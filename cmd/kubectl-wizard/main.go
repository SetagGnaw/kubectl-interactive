package main

import (
	"os"

	"github.com/SetagGnaw/kubectl-interactive/internal/cli"
)

var version = "dev"

func main() {
	os.Exit(cli.Main(cli.NewWizard, version))
}
