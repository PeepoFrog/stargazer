package main

import (
	"fmt"
	"github.com/PeepFrog/datastsciparser/internal/cli"
	"github.com/PeepFrog/datastsciparser/internal/presetflow"
	"github.com/PeepFrog/datastsciparser/internal/runflow"
)

func main() {
	opts := cli.MustParseOptions()
	if opts.ListProfiles {
		for _, profile := range presetflow.Profiles() {
			fmt.Printf("%s: %s\n", profile.Name, profile.Description)
		}
		return
	}
	runflow.MustRun(opts)
}
