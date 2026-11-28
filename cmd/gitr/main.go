// Command gitr rewrites git commit messages and branch names in the voice of
// outrageous personas.
//
// Install: go install github.com/Andr0id88/git-randomizer/v2/cmd/gitr@latest
package main

import (
	"os"

	"github.com/Andr0id88/git-randomizer/v2/internal/cli"
)

// Set at build time, e.g.
//
//	go build -ldflags "-X main.version=v1.2.3 -X main.commit=abc123 -X main.date=2026-11-27" ./cmd/gitr
//
// (GoReleaser's default ldflags set exactly these three.)
var (
	version = "dev"
	commit  = ""
	date    = ""
)

func main() {
	os.Exit(cli.Execute(cli.ResolveBuildInfo(version, commit, date)))
}
