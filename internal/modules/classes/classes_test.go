package classes

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
	"github.com/victorx98/sa2-cli/internal/testkit"
)

const (
	testClass    = "11111111-1111-4111-8111-111111111111"
	testStudent  = "22222222-2222-4222-8222-222222222222"
	testSession  = "33333333-3333-4333-8333-333333333333"
	testMentor   = "44444444-4444-4444-8444-444444444444"
	testContract = "55555555-5555-4555-8555-555555555555"
)

func response(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}
}

func testClient(f testkit.Transport) client {
	return client{api: api.Client{HTTP: &http.Client{Transport: f}}, origin: "https://fixture.invalid", token: []byte("fixture")}
}

func requireCode(t *testing.T, err error, code string) {
	t.Helper()
	problem, ok := clierr.Public(err)
	if !ok || problem.Code != code {
		t.Fatalf("error = %#v, want %s", err, code)
	}
}

func TestClassEnrollmentRevalidation(t *testing.T) {
	for _, tc := range []struct {
		name, selectedContract, enrolled, code string
	}{
		{"contract pair", testSession, "false", "CLASS_ENROLLMENT_CONTRACT_MISMATCH"},
		{"already enrolled", testContract, "true", "CLASS_STUDENT_ALREADY_ENROLLED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			c := testClient(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Method != http.MethodGet {
					t.Fatalf("unexpected write %s", r.Method)
				}
				switch r.URL.Path {
				case classesPath + "/" + testClass:
					return response(200, fmt.Sprintf(`{"id":%q,"name":"Fixture","type":"no_entitlement","status":"Active"}`, testClass)), nil
				case classesPath + "/" + testClass + "/enrollment-candidates":
					return response(200, fmt.Sprintf(`{"data":[{"id":%q,"enrolled":%s,"contracts":[{"id":%q}]}],"page":1,"total":1}`,
						testStudent, tc.enrolled, testContract)), nil
				}
				t.Fatalf("unexpected route %s", r.URL.Path)
				return nil, nil
			})
			_, err := c.members(context.Background(), options{resource: "students", action: "add", values: map[string]string{
				"class-id": testClass, "student-id": testStudent, "contract-id": tc.selectedContract,
			}}, true)
			requireCode(t, err, tc.code)
			if calls != 2 {
				t.Fatalf("requests = %d", calls)
			}
		})
	}
}

func TestClassSessionWriteFailures(t *testing.T) {
	for _, tc := range []struct {
		status     int
		body, code string
	}{
		{403, `{"message":"Only counselors of this class can perform this action"}`, "FORBIDDEN"},
		{400, `{"message":"Insufficient entitlement balance"}`, "API_ERROR"},
		{409, `{"code":"TIME_CONFLICT","message":"The mentor is busy"}`, "TIME_CONFLICT"},
		{500, `{"message":"Internal server error"}`, "CLASS_WRITE_OUTCOME_UNKNOWN"},
		{201, `{"status":"pending_meeting"}`, "CLASS_WRITE_OUTCOME_UNKNOWN"},
	} {
		t.Run(fmt.Sprintf("%d", tc.status), func(t *testing.T) {
			posts := 0
			c := testClient(func(r *http.Request) (*http.Response, error) {
				switch r.URL.Path {
				case classesPath + "/" + testClass:
					return response(200, fmt.Sprintf(`{"id":%q,"name":"Fixture","type":"external_hours","status":"Active"}`, testClass)), nil
				case classesPath + "/" + testClass + "/mentors":
					return response(200, fmt.Sprintf(`{"classId":%q,"mentors":[{"userId":%q}]}`, testClass, testMentor)), nil
				case sessionsPath + "/preview":
					return response(200, `{"canSchedule":true}`), nil
				case sessionsPath:
					if r.Method != http.MethodPost {
						t.Fatalf("method = %s", r.Method)
					}
					posts++
					return response(tc.status, tc.body), nil
				}
				t.Fatalf("unexpected route %s", r.URL.Path)
				return nil, nil
			})
			c.identity.Roles = []string{"Admin"}
			_, err := c.sessions(context.Background(), options{action: "create", values: map[string]string{
				"class-id": testClass, "mentor-id": testMentor, "title": "Fixture", "start": "2027-01-15T01:00:00Z",
			}}, true)
			if tc.status >= 400 && tc.status < 500 {
				var problem *api.BusinessError
				if !errors.As(err, &problem) || problem.Code != tc.code || problem.Status != tc.status || problem.Message == "" {
					t.Fatalf("unexpected business error: %#v", err)
				}
			} else {
				requireCode(t, err, tc.code)
			}
			if posts != 1 {
				t.Fatalf("submissions = %d", posts)
			}
		})
	}
}

func TestClassSessionWaitFailures(t *testing.T) {
	for _, tc := range []struct{ status, code string }{
		{"pending_meeting", "CLASS_SESSION_WAIT_TIMEOUT"},
		{"scheduled", "CLASS_SESSION_WAIT_TIMEOUT"},
		{"meeting_failed", "CLASS_MEETING_FAILED"},
		{"cancelled", "CLASS_SESSION_STATE_CONFLICT"},
	} {
		t.Run(tc.status, func(t *testing.T) {
			c := testClient(func(r *http.Request) (*http.Response, error) {
				if r.Method != http.MethodGet || r.URL.Path != sessionsPath+"/"+testSession {
					t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				return response(200, fmt.Sprintf(`{"id":%q,"classId":%q,"mentorUserId":%q,"status":%q,"meeting":null}`,
					testSession, testClass, testMentor, tc.status)), nil
			})
			_, err := c.waitFor(context.Background(), options{values: map[string]string{"id": testSession}, timeout: 100 * time.Millisecond})
			requireCode(t, err, tc.code)
			p, _ := clierr.Public(err)
			if p.SessionID != testSession || p.LastStatus != tc.status {
				t.Fatalf("wait error = %#v", p)
			}
		})
	}
}

func TestWaitForClassChangeVerifiesMeetingAndRevision(t *testing.T) {
	const current = "2027-01-15T09:00:00Z"
	const previous = "2027-01-15T08:00:00Z"
	actual := 90
	var record = sessionRecord{
		ID: testSession, Status: "scheduled", Revision: current,
		ScheduledAt: new(current), CalendarDuration: &actual,
		Meeting: &meeting{URL: "https://fixture.invalid/meeting", Status: "scheduled", ScheduleStartTime: new(previous), ScheduleDurationMins: &actual},
	}
	options := map[string]string{"for": "update", "revision": current, "start": current, "duration": "90"}
	if result, err := meetingProgress(options, record); err != nil || result != nil {
		t.Fatalf("stale meeting verified: %#v, %v", result, err)
	}
	record.Meeting.ScheduleStartTime = new(current)
	if result, err := meetingProgress(options, record); err != nil || result == nil {
		t.Fatalf("synced meeting not verified: %#v, %v", result, err)
	}
	record.Revision = previous
	_, err := meetingProgress(options, record)
	requireCode(t, err, "STALE_SESSION")
	record.Status = "cancelled"
	record.MeetingID = new(testSession)
	options = map[string]string{"for": "cancel", "revision": previous}
	if result, err := meetingProgress(options, record); err != nil || result != nil {
		t.Fatalf("uncancelled meeting verified: %#v, %v", result, err)
	}
	record.Meeting.Status = "cancelled"
	if result, err := meetingProgress(options, record); err != nil || result == nil {
		t.Fatalf("cancelled meeting not verified: %#v, %v", result, err)
	}
}
