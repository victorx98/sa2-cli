package args

import (
	"regexp"
	"slices"
)

var uuid = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func UUID(value string) bool { return uuid.MatchString(value) }
func Timezone(value string) bool {
	return slices.Contains([]string{"America/Los_Angeles", "America/Denver", "America/Chicago", "America/New_York", "Europe/London", "Asia/Shanghai", "Australia/Sydney"}, value)
}
