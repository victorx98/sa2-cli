package commsessions

import (
	"context"
	"errors"
	"flag"
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	cliargs "github.com/victorx98/sa2-cli/internal/platform/args"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

var ErrArgument = clierr.Argument
var ErrHelp = flag.ErrHelp

type Command struct {
	Name, Action string
	Values       map[string]string
	Timeout      time.Duration
}

var ErrCommDuration = clierr.New("INVALID_ARGUMENT", "Duration must be an integer of at least 15 minutes.", 2)

var errMissingRoute = &api.BusinessError{Status: 404, Code: "COMM_SESSIONS_API_NOT_DEPLOYED"}

func (c Client) get(ctx context.Context, path string, q url.Values, out any) error {
	return c.API.Call(ctx, c.Origin, c.Token, api.Call{Method: "GET", Path: path, Query: q, MissingRoute: errMissingRoute}, out)
}

const commPath = "/api/counselor/comm-sessions"
const CommHelp = `sa2 comm-sessions categories
sa2 comm-sessions list [--student-id ID] [--mentor-id ID] [--status STATUS] [--from YYYY-MM-DD] [--to YYYY-MM-DD] [--page N] [--page-size 1-100]
sa2 comm-sessions get --id ID
sa2 comm-sessions create --student-id ID --title TEXT --start RFC3339 --timezone ZONE [--mentor-id ID | --counselor-id ID] [--duration MIN] [--category CODE] [--description TEXT] [--confirm]
sa2 comm-sessions update --id ID [--title TEXT] [--description TEXT] [--start RFC3339 --timezone ZONE] [--duration MIN] [--confirm]
sa2 comm-sessions cancel --id ID --reason TEXT [--confirm]
sa2 comm-sessions wait --id ID [--timeout 60s]
Writes preview by default. List dates define a half-open UTC range. Minimum duration is 15 minutes.
`

func ParseComm(args []string) (Command, error) {
	cmd := Command{Values: map[string]string{}, Timeout: time.Minute}
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		return cmd, ErrHelp
	}
	cmd.Name = args[0]
	var required, optional string
	switch cmd.Name {
	case "categories":
	case "get":
		required = "id"
	case "wait":
		required = "id"
		optional = "timeout"
	case "list":
		optional = "student-id mentor-id status from to page page-size"
	case "create":
		required = "student-id title start timezone"
		optional = "mentor-id counselor-id duration category description"
		cmd.Values["duration"] = "15"
		cmd.Values["category"] = "regular"
	case "update":
		required = "id"
		optional = "title description start timezone duration"
	case "cancel":
		required = "id reason"
	default:
		return cmd, ErrArgument
	}
	flags := flag.NewFlagSet(cmd.Name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	for _, key := range strings.Fields(required + " " + optional) {
		flags.Func(key, "", func(v string) error {
			if key != "description" {
				v = strings.TrimSpace(v)
				if v == "" {
					return ErrArgument
				}
			}
			cmd.Values[key] = v
			return nil
		})
	}
	var confirm bool
	if cmd.Name == "create" || cmd.Name == "update" || cmd.Name == "cancel" {
		flags.BoolVar(&confirm, "confirm", false, "")
	}
	if err := flags.Parse(args[1:]); errors.Is(err, flag.ErrHelp) {
		return cmd, ErrHelp
	} else if err != nil || flags.NArg() != 0 {
		return cmd, ErrArgument
	}
	if confirm {
		cmd.Action = "confirm"
	}
	v := cmd.Values
	for _, key := range strings.Fields(required) {
		if v[key] == "" {
			return cmd, ErrArgument
		}
	}
	if v["counselor-id"] != "" && v["mentor-id"] != "" || (v["start"] == "") != (v["timezone"] == "") || cmd.Name == "update" && len(v) == 1 {
		return cmd, ErrArgument
	}
	if raw, ok := v["duration"]; ok {
		duration, err := strconv.ParseInt(raw, 10, 32)
		if err != nil || duration < 15 {
			return cmd, ErrCommDuration
		}
	}
	if status := v["status"]; status != "" && !slices.Contains([]string{"pending_meeting", "scheduled", "completed", "cancelled", "meeting_failed"}, status) {
		return cmd, ErrArgument
	}
	timeout, err := cliargs.Schedule(v, cliargs.ScheduleLimits{MinDuration: 15, MaxPageSize: 100, RequireMatchingOffset: true}, cmd.Timeout)
	cmd.Timeout = timeout
	if err != nil {
		return cmd, ErrArgument
	}
	return cmd, nil
}

var commFields = map[string]string{
	"student-id": "studentId", "mentor-id": "mentorId", "counselor-id": "counselorId",
	"title": "title", "description": "description", "duration": "durationMins",
	"start": "scheduledAt", "timezone": "bookingTimeZone", "category": "category", "reason": "reason",
	"status": "status", "from": "startDate", "to": "endDate", "page": "page", "page-size": "pageSize",
}

type commName struct {
	En string `json:"en"`
	Zh string `json:"zh"`
}

type commRecord struct {
	ID              string  `json:"id"`
	Status          string  `json:"status"`
	StudentID       string  `json:"studentUserId"`
	MentorID        *string `json:"mentorUserId"`
	CounselorID     *string `json:"counselorUserId"`
	CreatorID       string  `json:"createdByCounselorId"`
	Title           string  `json:"title"`
	Description     *string `json:"description"`
	Start           *string `json:"scheduledAt"`
	BookingTimeZone *string `json:"bookingTimeZone"`
	Duration        *int    `json:"durationMins"`
	Category        string  `json:"category"`
	MeetingID       *string `json:"meetingId"`
	MeetingProvider *string `json:"meetingProvider"`
	Meeting         *struct {
		Status         string  `json:"status"`
		MeetingNo      string  `json:"meetingNo"`
		ScheduledStart *string `json:"scheduleStartTime"`
	} `json:"meeting,omitempty"`
	StudentName     *commName `json:"studentName"`
	MentorName      *commName `json:"mentorName"`
	CounselorName   *commName `json:"counselorName"`
	CreatorName     *commName `json:"createdByCounselorName"`
	CancelledReason *string   `json:"cancelledReason"`
}

func (c Client) commDetail(ctx context.Context, id string) (commRecord, error) {
	var record commRecord
	err := c.get(ctx, commPath+"/"+id, nil, &record)
	if err == nil && (record.ID != id || record.Status == "") {
		err = api.ErrInvalidResponse
	}
	return record, err
}

func (c Client) waitComm(ctx context.Context, cmd Command) (any, error) {
	id := cmd.Values["id"]
	ctx, cancel := context.WithTimeout(ctx, cmd.Timeout)
	defer cancel()
	last := ""
	for {
		record, err := c.commDetail(ctx, id)
		if ctx.Err() == context.DeadlineExceeded {
			break
		}
		if err != nil {
			return nil, err
		}
		last = record.Status
		switch last {
		case "scheduled", "completed", "cancelled":
			return record, nil
		case "meeting_failed":
			return nil, &clierr.Error{Code: "COMM_MEETING_FAILED", Message: "Meeting creation failed.", Exit: 1, SessionID: id, LastStatus: last}
		case "pending_meeting":
		default:
			return nil, api.ErrInvalidResponse
		}
		select {
		case <-ctx.Done():
			if ctx.Err() != context.DeadlineExceeded {
				return nil, ctx.Err()
			}
		case <-time.After(time.Second):
		}
		if ctx.Err() == context.DeadlineExceeded {
			break
		}
	}
	return nil, &clierr.Error{Code: "COMM_WAIT_TIMEOUT", Message: "Resume wait using the same session ID.", Exit: 1, SessionID: id, LastStatus: last}
}

type commCategory struct {
	Code      string `json:"code"`
	NameEn    string `json:"nameEn"`
	NameZh    string `json:"nameZh"`
	SortOrder int    `json:"sortOrder"`
}

func (c Client) commCategories(ctx context.Context) ([]commCategory, error) {
	var categories []commCategory
	if err := c.get(ctx, commPath+"/categories", nil, &categories); err != nil {
		return nil, err
	}
	if categories == nil {
		return nil, api.ErrInvalidResponse
	}
	for _, category := range categories {
		if category.Code == "" {
			return nil, api.ErrInvalidResponse
		}
	}
	return categories, nil
}

type commPage struct {
	Data       []commRecord `json:"data"`
	Page       int          `json:"page"`
	PageSize   int          `json:"pageSize"`
	Total      int          `json:"total"`
	TotalPages int          `json:"totalPages"`
}

func (c Client) commList(ctx context.Context, q url.Values) (commPage, error) {
	var list commPage
	err := c.get(ctx, commPath, q, &list)
	if err == nil && (list.Data == nil || list.Page < 1 || list.PageSize < 1 || list.TotalPages < 1 || list.Total < 0 || len(list.Data) > list.PageSize) {
		err = api.ErrInvalidResponse
	}
	return list, err
}

func (c Client) RunComm(ctx context.Context, cmd Command, decision app.Decision) (any, error) {
	v := cmd.Values
	id := v["id"]
	path := commPath
	switch cmd.Name {
	case "categories":
		return c.commCategories(ctx)
	case "list":
		q := url.Values{}
		for k, value := range v {
			q.Set(commFields[k], value)
		}
		return c.commList(ctx, q)
	case "get":
		return c.commDetail(ctx, id)
	case "wait":
		return c.waitComm(ctx, cmd)
	}
	body := map[string]any{}
	for k, value := range v {
		if k == "id" {
			continue
		}
		if k == "duration" {
			n, _ := strconv.Atoi(value)
			body["durationMins"] = n
		} else {
			body[commFields[k]] = value
		}
	}
	preview := map[string]any{"preview": true, "action": cmd.Name, "changes": body}
	method := "POST"
	if cmd.Name == "create" {
		if _, err := c.commList(ctx, url.Values{"studentId": {v["student-id"]}, "pageSize": {"1"}}); err != nil {
			return nil, err
		}
		categories, err := c.commCategories(ctx)
		if err != nil {
			return nil, err
		}
		found := false
		for _, cat := range categories {
			if cat.Code == v["category"] {
				found = true
				break
			}
		}
		if !found {
			return nil, clierr.New("INVALID_COMM_CATEGORY", "Choose an active category from comm-sessions categories.", 1)
		}
		target := v["counselor-id"]
		if target == "" {
			target = c.Actor
		}
		calendar := []string{v["student-id"]}
		if v["mentor-id"] != "" {
			calendar = append(calendar, v["mentor-id"])
		}
		preview["createdByCounselorId"] = c.Actor
		preview["counselorUserId"] = target
		preview["calendarUserIds"] = calendar
		preview["meetingProvider"] = "feishu"
	} else {
		record, err := c.commDetail(ctx, id)
		if err != nil {
			return nil, err
		}
		if record.Status != "scheduled" && !(cmd.Name == "cancel" && record.Status == "pending_meeting") {
			return nil, &clierr.Error{Code: "COMM_SESSION_STATE_CONFLICT", Message: "This operation is unavailable for the current session state.", Exit: 1, SessionID: id, LastStatus: record.Status}
		}
		preview["before"] = record
		path += "/" + id
		if cmd.Name == "cancel" {
			path += "/cancel"
		} else {
			method = "PATCH"
		}
	}
	preview["meetingSync"] = "asynchronous"
	preview["participantNotifications"] = "may be sent"
	return decision.Apply(preview, func() (any, error) {
		var receipt struct {
			SessionID   string `json:"sessionId"`
			ID          string `json:"id"`
			Status      string `json:"status"`
			ScheduledAt string `json:"scheduledAt"`
		}
		err := c.API.Call(ctx, c.Origin, c.Token, api.Call{Method: method, Path: path, Body: body, MissingRoute: errMissingRoute}, &receipt)
		if err == nil {
			valid := receipt.ID == id && receipt.Status == "scheduled"
			switch cmd.Name {
			case "create":
				valid = cliargs.UUID(receipt.SessionID) && receipt.Status == "pending_meeting" && receipt.ScheduledAt != ""
			case "cancel":
				valid = receipt.ID == id && receipt.Status == "cancelled"
			}
			if !valid {
				err = api.ErrOutcomeUnknown
			}
		}
		if errors.Is(err, api.ErrOutcomeUnknown) {
			message := "Read the original session ID before retrying."
			if cmd.Name == "create" {
				message = "Check comm-sessions list for student " + v["student-id"] + " at " + v["start"] + " before retrying."
			}
			return nil, &clierr.Error{Code: "COMM_SESSION_OUTCOME_UNKNOWN", Message: message, Exit: 1, SessionID: id}
		}
		if err != nil {
			return nil, err
		}
		if cmd.Name == "create" {
			return map[string]any{"sessionId": receipt.SessionID, "status": receipt.Status, "scheduledAt": receipt.ScheduledAt}, nil
		}
		return map[string]any{"sessionId": id, "status": receipt.Status, "externalMeetingSync": "unverified"}, nil
	})
}
