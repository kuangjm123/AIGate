package main

import (
	"os"

	"github.com/kuangjm123/AIGate/internal/agent/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
