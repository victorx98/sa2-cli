package mockinterviews

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	cliargs "github.com/victorx98/sa2-cli/internal/platform/args"
)

type aiField struct {
	Key      string          `json:"key"`
	Label    string          `json:"label"`
	Type     string          `json:"type"`
	Required bool            `json:"required"`
	Options  json.RawMessage `json:"options"`
}
type aiType struct {
	ID                      string `json:"id"`
	Name                    string `json:"name"`
	Language                string `json:"language"`
	RecommendedDurationMins int    `json:"recommendedDurationMins"`
	MaxDurationMins         int    `json:"maxDurationMins"`
	QuestionInputSchema     struct {
		Fields []aiField `json:"fields"`
	} `json:"questionInputSchema"`
}
type aiOptions struct{ typeID, setupJSON, context string }

func parseAICreate(args []string) (interviewOptions, error) {
	var o interviewOptions
	o.action = "ai-create"
	f := flag.NewFlagSet("interviews ai-create", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.StringVar(&o.studentName, "student-name", "", "")
	f.StringVar(&o.studentEmail, "student-email", "", "")
	f.StringVar(&o.studentID, "student-id", "", "")
	f.StringVar(&o.ai.typeID, "type-id", "", "")
	f.StringVar(&o.title, "title", "", "")
	f.IntVar(&o.duration, "duration", 0, "")
	f.StringVar(&o.ai.setupJSON, "setup-json", "", "")
	f.StringVar(&o.ai.context, "context", "", "")
	f.BoolVar(&o.confirm, "confirm", false, "")
	if err := f.Parse(args[1:]); err != nil {
		return o, err
	}
	if f.NArg() != 0 {
		return o, errInterview
	}
	var missing []string
	if o.studentName == "" && o.studentEmail == "" && o.studentID == "" {
		missing = append(missing, "--student-name, --student-email or --student-id")
	}
	if o.ai.typeID == "" {
		missing = append(missing, "--type-id (see sa2 interviews types)")
	}
	if strings.TrimSpace(o.title) == "" {
		missing = append(missing, "--title")
	}
	if len(missing) > 0 {
		return o, fmt.Errorf("%w: missing %s", errInterview, strings.Join(missing, ", "))
	}
	if countStudentSelectors(o) != 1 || (o.studentID != "" && !cliargs.UUID(o.studentID)) || !cliargs.UUID(o.ai.typeID) || o.duration < 0 || o.duration > 120 {
		return o, errInterview
	}
	return o, nil
}

func (a client) listAIInterviewTypes(ctx context.Context, origin string, token []byte) (any, error) {
	var types []aiType
	if err := a.API.Call(ctx, origin, token, api.Call{Method: http.MethodGet, Path: "/api/interviews/types"}, &types); err != nil {
		return nil, err
	}
	if types == nil {
		return nil, api.ErrInvalidResponse
	}
	return types, nil
}

func readSetup(path string) (map[string]any, error) {
	if path == "" {
		return map[string]any{}, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("%w: --setup-json cannot be read", errInterview)
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if err != nil || len(raw) > 1<<20 {
		return nil, fmt.Errorf("%w: --setup-json is too large", errInterview)
	}
	var setup map[string]any
	if json.Unmarshal(raw, &setup) != nil || setup == nil {
		return nil, fmt.Errorf("%w: --setup-json must contain a JSON object", errInterview)
	}
	return setup, nil
}

func missingAIFields(t aiType, setup map[string]any) []string {
	var missing []string
	for _, field := range t.QuestionInputSchema.Fields {
		if !field.Required {
			continue
		}
		v, ok := setup[field.Key]
		empty := !ok || v == nil
		if s, is := v.(string); is && strings.TrimSpace(s) == "" {
			empty = true
		}
		if a, is := v.([]any); is && len(a) == 0 {
			empty = true
		}
		if empty {
			label := field.Label
			if label == "" {
				label = field.Key
			}
			missing = append(missing, label+" (setup key: "+field.Key+")")
		}
	}
	return missing
}

func (a client) createAIInterview(ctx context.Context, origin string, token []byte, o interviewOptions, decision app.Decision) (any, error) {
	typesAny, err := a.listAIInterviewTypes(ctx, origin, token)
	if err != nil {
		return nil, err
	}
	var selected *aiType
	for _, t := range typesAny.([]aiType) {
		if t.ID == o.ai.typeID {
			copy := t
			selected = &copy
			break
		}
	}
	if selected == nil {
		return nil, fmt.Errorf("%w: --type-id is not a published interview type; run sa2 interviews types", errInterview)
	}
	setup, err := readSetup(o.ai.setupJSON)
	if err != nil {
		return nil, err
	}
	if missing := missingAIFields(*selected, setup); len(missing) > 0 {
		return nil, fmt.Errorf("%w: missing setup information for %s: %s; provide --setup-json", errInterview, selected.Name, strings.Join(missing, ", "))
	}
	duration := o.duration
	max := selected.MaxDurationMins
	if max == 0 {
		max = 30
	}
	if duration == 0 {
		duration = selected.RecommendedDurationMins
		if duration == 0 {
			duration = 30
		}
		if duration > max {
			duration = max
		}
	}
	if duration < 5 || duration > max {
		return nil, fmt.Errorf("%w: --duration must be 5-%d for this type", errInterview, max)
	}
	id := o.studentID
	if id == "" {
		id, err = a.findInterviewStudent(ctx, origin, token, o.studentName, o.studentEmail)
		if err != nil {
			return nil, err
		}
	}
	preview := map[string]any{"studentName": o.studentName, "studentEmail": o.studentEmail, "interviewTypeId": selected.ID, "interviewType": selected.Name, "title": o.title, "durationMins": duration, "setupInput": setup, "submitted": false}
	return decision.Apply(preview, func() (any, error) {
		body := map[string]any{"interviewTypeId": selected.ID, "title": o.title, "durationMins": duration, "setupInput": setup}
		if strings.TrimSpace(o.ai.context) != "" {
			body["context"] = strings.TrimSpace(o.ai.context)
		}
		var link struct {
			ID              string `json:"id"`
			InterviewTypeID string `json:"interviewTypeId"`
			Status          string `json:"status"`
		}
		err = a.API.Call(ctx, origin, token, api.Call{Method: http.MethodPost, Path: "/api/counselor/interviews/links", Body: body}, &link)
		if errors.Is(err, api.ErrOutcomeUnknown) {
			return nil, errInterviewUnknown
		}
		if err != nil {
			return nil, err
		}
		if !cliargs.UUID(link.ID) || link.InterviewTypeID != selected.ID {
			return nil, errInterviewUnknown
		}
		preview["submitted"] = true
		preview["linkId"] = link.ID
		preview["status"] = link.Status
		var invite map[string]any
		err = a.API.Call(ctx, origin, token, api.Call{Method: http.MethodPost, Path: "/api/counselor/interviews/links/" + link.ID + "/invite", Body: map[string]string{"inviteeType": "sa_user", "userId": id}}, &invite)
		if err != nil {
			preview["invited"] = false
			preview["inviteError"] = err.Error()
			return preview, nil
		}
		preview["invited"] = true
		if sent, ok := invite["emailSent"]; ok {
			preview["emailSent"] = sent
		}
		return preview, nil
	})
}
