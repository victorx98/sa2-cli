package settings

import (
	"context"
	"flag"
	"io"
	"net/http"
	"strings"

	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const serviceTypesHelp = `sa2 service-types list [--all]
Lists active service types. --all includes inactive service types.
`

func parseServiceTypes(args []string) (bool, error) {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		return false, flag.ErrHelp
	}
	if args[0] != "list" {
		return false, clierr.Argument
	}
	flags := flag.NewFlagSet("service-types list", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	all := flags.Bool("all", false, "")
	if err := flags.Parse(args[1:]); err != nil {
		return false, err
	}
	if flags.NArg() != 0 {
		return false, clierr.Argument
	}
	return *all, nil
}

type serviceTypeItem struct {
	ID          string  `json:"id,omitempty"`
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Status      string  `json:"status,omitempty"`
}

func (a client) listServiceTypes(ctx context.Context, origin string, token []byte, all bool) ([]serviceTypeItem, error) {
	path := "/api/dictionaries/service-types"
	if all {
		path += "/all"
	}
	var items []serviceTypeItem
	if all {
		if err := a.API.Call(ctx, origin, token, api.Call{Method: http.MethodGet, Path: path}, &items); err != nil {
			return nil, err
		}
	} else {
		var response struct {
			Data []serviceTypeItem `json:"data"`
		}
		if err := a.API.Call(ctx, origin, token, api.Call{Method: http.MethodGet, Path: path}, &response); err != nil {
			return nil, err
		}
		items = response.Data
	}
	if items == nil {
		return nil, api.ErrInvalidResponse
	}
	for _, item := range items {
		if strings.TrimSpace(item.Code) == "" || strings.TrimSpace(item.Name) == "" || (all && (item.ID == "" || item.Status == "")) {
			return nil, api.ErrInvalidResponse
		}
	}
	return items, nil
}
