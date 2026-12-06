// tfx is a two-pane file manager for the terminal.
package main

import (
	"os"

	"github.com/babarot/tfx/internal/app"
)

func main() {
	os.Exit(app.Run(os.Args[1:], os.Stdout, os.Stderr))
}
