package app

import (
	"encoding/json"
	"strings"

	"github.com/victorx98/sa2-cli/internal/platform/catalog"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

func newPreflight(roles []string) (func(method, path string) error, error) {
	operations, err := catalog.AccessOperations("")
	if err != nil {
		return nil, err
	}
	return func(method, path string) error {
		for _, operation := range operations {
			if operation.Method != method || !sameRoute(operation.Path, path) {
				continue
			}
			var access struct {
				RolesAnyOf []string `json:"rolesAnyOf"`
			}
			if err := json.Unmarshal(operation.Access, &access); err != nil || len(access.RolesAnyOf) == 0 {
				return nil
			}
			for _, allowed := range access.RolesAnyOf {
				for _, role := range roles {
					if strings.EqualFold(role, allowed) {
						return nil
					}
				}
			}
			return clierr.New("PREFLIGHT_ROLE_FORBIDDEN", "Current role is not allowed by this CLI build's API snapshot. Retry with --skip-preflight if the server policy has changed.", 3)
		}
		return nil
	}, nil
}

func sameRoute(template, path string) bool {
	want, got := strings.Split(template, "/"), strings.Split(path, "/")
	if len(want) != len(got) {
		return false
	}
	for i := range want {
		if want[i] == got[i] {
			continue
		}
		if !strings.HasPrefix(want[i], "{") || !strings.HasSuffix(want[i], "}") || got[i] == "" {
			return false
		}
	}
	return true
}
