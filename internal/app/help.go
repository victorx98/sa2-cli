package app

import (
	"fmt"
	"io"

	"github.com/victorx98/sa2-cli/internal/platform/config"
)

func (r Registry) help(w io.Writer, command Command) {
	if command.Help != "" {
		fmt.Fprint(w, command.Help)
		return
	}
	fmt.Fprint(w, `sa2 [--dev | --api-url ORIGIN] [--skip-preflight] <command>

`)
	for _, c := range r.ordered {
		if c.Overview != "" {
			fmt.Fprintln(w, c.Overview)
		}
	}
	fmt.Fprint(w, `
  --dev                                 Use local sa2-api at `+config.DevelopmentOrigin+`
  --api-url ORIGIN                      Overrides SA2_API_URL and config.json
  --skip-preflight                     Defer role checks to the API
  --help                                Show help
  --version                             Show the CLI version

  Configuration: sa2-cli/config.json in the user configuration directory
  Default API origin: `+config.DefaultOrigin+`
`)
}
