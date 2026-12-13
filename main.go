// Command cckit scaffolds and checks Roblox game projects.
package main

import (
	"os"

	"github.com/CrescentCalling/cckit/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
