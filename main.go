// Command eyas is a web frontend for hiera-eyaml compatible encryption.
package main

import (
	"os"

	"github.com/joernott/eyas/cmd"
	"github.com/joernott/eyas/web"
)

func main() {
	cmd.Static = web.FS
	if err := cmd.Execute(); err != nil {
		os.Exit(1)
	}
}
