package placement

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/victorx98/sa2-cli/internal/platform/args"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const maxInputSize = 1 << 20

var (
	applicationTypes = []string{"direct", "proxy", "referral", "bd"}
	statuses         = []string{"introduced", "recommended", "interested", "not_interested", "mismatched", "unable_to_apply",
		"revoked", "mentor_assigned", "submitted", "interview_invitation", "interview_scheduled", "interviewed",
		"assessment_received", "assessment_completed", "interview_terminated", "got_offer", "rejected", "expired", "deleted"}
	jobTypes        = []string{"full-time", "internship", "part-time"}
	workModes       = []string{"onsite", "remote", "hybrid", "both", "na"}
	levels          = []string{"entry_level", "mid_level", "senior_level"}
	jobStatuses     = []string{"active", "inactive", "expired"}
	bdKinds         = []string{"standard", "guaranteed"}
	orders          = []string{"asc", "desc"}
	scopes          = []string{"mine", "all"}
	dateFields      = []string{"recommendedAt", "updatedAt", "statusChangedAt", "currentStatusAt"}
	applicationSort = []string{"createdAt", "submittedAt", "updatedAt", "statusChangedAt", "recommendedAt", "status",
		"studentName", "companyName", "jobTitle", "applicationType", "receiveInterviewTime", "interestedAt",
		"notInterestedAt", "mentorAssignedAt", "interviewInvitationAt", "interviewScheduledAt", "interviewedAt",
		"assessmentReceivedAt", "assessmentCompletedAt", "gotOfferAt", "rejectedAt"}
)

var (
	countryCode = regexp.MustCompile(`^[A-Z]{2}$`)
	fieldName   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,39}$`)
	externalID  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,199}$`)
	titleKey    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,119}$`)
	period      = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)
)

// options holds one validated command. Fields that do not apply stay empty.
type options struct {
	group, action string
	query         url.Values
	id, studentID string
	appType       string
	full, confirm bool

	titleKey      string
	applicationID string
	body          map[string]any

	target, fromStatus string
	reason, mentorID   string
}

func newFlags() *flag.FlagSet {
	flags := flag.NewFlagSet("placement", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	return flags
}

func parseFlags(flags *flag.FlagSet, argv []string) error {
	if err := flags.Parse(argv); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return flag.ErrHelp
		}
		return clierr.Argument
	}
	if flags.NArg() != 0 {
		return clierr.Argument
	}
	return nil
}

func invalid(option, expected string) error {
	return clierr.New("INVALID_ARGUMENT", fmt.Sprintf("Use %s for --%s.", expected, option), 2)
}

func oneOf(option, value string, allowed []string) error {
	if value == "" || slices.Contains(allowed, value) {
		return nil
	}
	return invalid(option, strings.Join(allowed, ", "))
}

func uuid(option, value string, required bool) error {
	if value == "" && !required || args.UUID(value) {
		return nil
	}
	return invalid(option, "a UUID")
}

// list splits a comma-separated option and rejects empty items.
func list(option, value string, check func(string) bool) ([]string, error) {
	if value == "" {
		return nil, nil
	}
	var items []string
	for _, item := range strings.Split(value, ",") {
		item = strings.TrimSpace(item)
		if item == "" || len(item) > 200 || check != nil && !check(item) {
			return nil, invalid(option, "comma-separated values")
		}
		items = append(items, item)
	}
	return items, nil
}

func text(option, value string, max int) error {
	if len([]rune(value)) > max || strings.ContainsAny(value, "\x00\r\n") {
		return invalid(option, fmt.Sprintf("a single line of at most %d characters", max))
	}
	return nil
}

func date(option, value string) error {
	if value == "" {
		return nil
	}
	if _, err := time.Parse("2006-01-02", value); err == nil {
		return nil
	}
	if _, err := time.Parse(time.RFC3339, value); err == nil {
		return nil
	}
	return invalid(option, "YYYY-MM-DD or an RFC3339 time")
}

func paging(query url.Values, page, size int) error {
	if page < 1 {
		return invalid("page", "a page number from 1")
	}
	if size < 1 || size > 100 {
		return invalid("page-size", "a number from 1 to 100")
	}
	query.Set("page", strconv.Itoa(page))
	query.Set("pageSize", strconv.Itoa(size))
	return nil
}

func setAll(query url.Values, key string, values []string) {
	for _, v := range values {
		query.Add(key, v)
	}
}

func setIf(query url.Values, key, value string) {
	if value != "" {
		query.Set(key, value)
	}
}

// readInput reads a private JSON object, such as a request body draft.
func readInput(path string) (map[string]any, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, clierr.New("INVALID_ARGUMENT", "Could not read the --input file.", 2)
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, maxInputSize+1))
	if err != nil || len(raw) > maxInputSize {
		return nil, clierr.New("INVALID_ARGUMENT", "Use a readable --input file of at most 1 MiB.", 2)
	}
	var body map[string]any
	if json.Unmarshal(raw, &body) != nil || body == nil {
		return nil, clierr.New("INVALID_ARGUMENT", "The --input file must contain one JSON object.", 2)
	}
	return body, nil
}

// checkFields rejects keys the request schema does not declare, so typos fail
// before anything is sent.
func checkFields(body map[string]any, properties map[string]json.RawMessage) error {
	if len(properties) == 0 {
		return clierr.New("INTERNAL_ERROR", "The bundled request schema could not be read.", 1)
	}
	for key := range body {
		if _, ok := properties[key]; !ok {
			return clierr.New("INVALID_ARGUMENT", fmt.Sprintf("The request does not accept the field %q. Check the schema command.", key), 2)
		}
	}
	return nil
}

func isHelp(arg string) bool { return arg == "--help" || arg == "-h" }
