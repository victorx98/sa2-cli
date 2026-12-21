// Package booking implements the sessions CLI protocol.
package sessions

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	_ "time/tzdata"

	cliargs "github.com/victorx98/sa2-cli/internal/platform/args"
)

var ErrArgument = errors.New("invalid sessions command")
var ErrHelp = flag.ErrHelp

const Help = `sa2 sessions find --kind student|mentor --text TEXT [--purpose identity]
--purpose identity uses the general student search and includes email when available; student only.
sa2 sessions options --student-id ID --mentor-id ID [--contract-id ID]
sa2 sessions slots --student-id ID --mentor-id ID --from YYYY-MM-DD --to YYYY-MM-DD --timezone ZONE [--duration MIN]
sa2 sessions list [--student-id ID] [--mentor-id ID] [--from YYYY-MM-DD --to YYYY-MM-DD] [--status STATUS] [--page N] [--page-size 1-100]
sa2 sessions get --id ID
sa2 sessions plan create --student-id ID --mentor-id ID --contract-id ID --type-id ID --entitlement Internal|External|ExternalChina --start RFC3339 --timezone ZONE --duration MIN --title TEXT [--notes TEXT] [--notes-visibility shared|mentor-only] --out FILE
sa2 sessions plan reschedule --id ID --start RFC3339 --timezone ZONE --duration MIN --out FILE
sa2 sessions plan cancel --id ID --reason TEXT --out FILE
sa2 sessions create|reschedule|cancel --plan FILE --confirm
sa2 sessions operation --request-id ID
sa2 sessions wait --request-id ID [--timeout 60s]
ExternalChina deducts external hours taught by China-based mentors.
Ranges are half open. List dates are UTC; slots dates use the specified time zone.
`

type Command struct {
	Name, Action string
	Confirmed    bool
	Values       map[string]string
	Timeout      time.Duration
}

func Parse(args []string) (Command, error) {
	cmd := Command{Values: map[string]string{}, Timeout: time.Minute}
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		return cmd, ErrHelp
	}
	cmd.Name = args[0]
	args = args[1:]
	var required, optional string
	switch cmd.Name {
	case "find":
		required = "kind text"
		optional = "purpose"
	case "options":
		required = "student-id mentor-id"
		optional = "contract-id"
	case "slots":
		required = "student-id mentor-id from to timezone"
		optional = "duration"
		cmd.Values["duration"] = "60"
	case "list":
		optional = "student-id mentor-id from to status page page-size"
	case "get":
		required = "id"
	case "operation":
		required = "request-id"
	case "wait":
		required = "request-id"
		optional = "timeout"
	case "plan":
		if len(args) == 0 || args[0] == "--help" {
			return cmd, ErrHelp
		}
		cmd.Action = args[0]
		args = args[1:]
		switch cmd.Action {
		case "create":
			required = "student-id mentor-id contract-id type-id entitlement start timezone duration title out"
			optional = "notes notes-visibility"
			cmd.Values["notes-visibility"] = "shared"
		case "reschedule":
			required = "id start timezone duration out"
		case "cancel":
			required = "id reason out"
		default:
			return cmd, ErrArgument
		}
	case "create", "reschedule", "cancel":
		cmd.Action = cmd.Name
		required = "plan"
	default:
		return cmd, ErrArgument
	}
	flags := flag.NewFlagSet(cmd.Name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	params := map[string]*string{}
	for _, k := range strings.Fields(required + " " + optional) {
		params[k] = flags.String(k, cmd.Values[k], "")
	}
	commit := cmd.Name == cmd.Action
	if commit {
		flags.BoolVar(&cmd.Confirmed, "confirm", false, "")
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return cmd, ErrHelp
		}
		return cmd, ErrArgument
	}
	if flags.NArg() != 0 || commit && !cmd.Confirmed {
		return cmd, ErrArgument
	}
	for k, v := range params {
		cmd.Values[k] = strings.TrimSpace(*v)
	}
	for _, k := range strings.Fields(required) {
		if cmd.Values[k] == "" {
			return cmd, ErrArgument
		}
	}
	return validateValues(cmd)
}

func validateValues(cmd Command) (Command, error) {
	values := cmd.Values
	if kind := values["kind"]; kind != "" && kind != "student" && kind != "mentor" {
		return cmd, ErrArgument
	}
	if purpose := values["purpose"]; purpose != "" && (purpose != "identity" || values["kind"] != "student") {
		return cmd, ErrArgument
	}
	if group := values["entitlement"]; group != "" && !slices.Contains([]string{"Internal", "External", "ExternalChina"}, group) {
		return cmd, ErrArgument
	}
	if visibility := values["notes-visibility"]; visibility != "" && visibility != "shared" && visibility != "mentor-only" {
		return cmd, ErrArgument
	}
	if status := values["status"]; status != "" && !slices.Contains([]string{"pending_meeting", "scheduled", "completed", "cancelled", "meeting_failed"}, status) {
		return cmd, ErrArgument
	}
	var maxRange time.Duration
	if cmd.Name == "slots" {
		maxRange = 7 * 24 * time.Hour
	}
	timeout, err := cliargs.Schedule(values, cliargs.ScheduleLimits{MinDuration: 15, MaxPageSize: 100, MaxRange: maxRange}, cmd.Timeout)
	cmd.Timeout = timeout
	if err != nil {
		return cmd, ErrArgument
	}
	return cmd, nil
}
func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	x := hex.EncodeToString(b[:])
	return fmt.Sprintf("%s-%s-%s-%s-%s", x[:8], x[8:12], x[12:16], x[16:20], x[20:]), nil
}
