package args

import (
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

type ScheduleLimits struct {
	MinDuration, MaxPageSize int
	MaxRange                 time.Duration
	RequireMatchingOffset    bool
}

// Schedule validates the supplied flags, normalizes UUIDs in place and returns the polling timeout.
func Schedule(values map[string]string, limits ScheduleLimits, timeout time.Duration) (time.Duration, error) {
	for k, v := range values {
		if v == "" {
			continue
		}
		switch {
		case k == "id" || strings.HasSuffix(k, "-id"):
			if !UUID(v) {
				return timeout, clierr.Argument
			}
			values[k] = strings.ToLower(v)
		case k == "timezone":
			if !Timezone(v) {
				return timeout, clierr.Argument
			}
		case k == "duration":
			n, e := strconv.Atoi(v)
			if e != nil || n < limits.MinDuration || int64(n) > 2147483647 {
				return timeout, clierr.Argument
			}
		case k == "page" || k == "page-size":
			n, e := strconv.Atoi(v)
			if e != nil || n < 1 || k == "page-size" && n > limits.MaxPageSize {
				return timeout, clierr.Argument
			}
		case k == "from" || k == "to":
			if _, e := time.Parse(time.DateOnly, v); e != nil {
				return timeout, clierr.Argument
			}
		case k == "timeout":
			d, e := time.ParseDuration(v)
			if e != nil || d <= 0 {
				return timeout, clierr.Argument
			}
			timeout = d
		}
	}
	v := values
	if v["from"] != "" && v["to"] != "" {
		f, _ := time.Parse(time.DateOnly, v["from"])
		t, _ := time.Parse(time.DateOnly, v["to"])
		if !t.After(f) || limits.MaxRange > 0 && t.Sub(f) > limits.MaxRange {
			return timeout, clierr.Argument
		}
	}
	if v["start"] != "" {
		t, e := time.Parse(time.RFC3339, v["start"])
		if e != nil {
			return timeout, clierr.Argument
		}
		loc, e := time.LoadLocation(v["timezone"])
		if e != nil {
			return timeout, clierr.Argument
		}
		_, off := t.Zone()
		_, actual := t.In(loc).Zone()
		if (limits.RequireMatchingOffset || !strings.HasSuffix(v["start"], "Z")) && off != actual {
			return timeout, clierr.Argument
		}
	}
	return timeout, nil
}
