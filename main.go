// Root shim so `go build .` in a checkout keeps working. `go install
// github.com/Andr0id88/git-randomizer/v2@latest` works too, but names the
// binary "git-randomizer"; prefer
// `go install github.com/Andr0id88/git-randomizer/v2/cmd/gitr@latest` for "gitr".
package main

import (
	"os"

	"github.com/Andr0id88/git-randomizer/v2/internal/cli"
)

// Set with -ldflags "-X main.version=... -X main.commit=... -X main.date=...".
var (
	version = "dev"
	commit  = ""
	date    = ""
)

func main() {
	os.Exit(cli.Execute(cli.ResolveBuildInfo(version, commit, date)))
}
