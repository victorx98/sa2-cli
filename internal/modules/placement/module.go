// Package placement provides the job posting and job application commands.
// Every application type (direct, proxy, referral and BD) shares the same
// job_applications records and status flow in SA2.
package placement

import (
	"net/http"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
)

const (
	jobsQuery         = "/api/query/placement/jobs"
	jobsTotal         = "/api/query/placement/jobs/total"
	jobPositions      = "/api/placement/job-positions"
	applicationsQuery = "/api/query/placement/job-applications"
	applicationsWrite = "/api/placement/job-applications"
	marketStats       = "/api/job-market-stats"
	reminders         = "/api/dashboard/counselor/job-recommendation-reminders"
)

var notDeployed = &api.BusinessError{Status: http.StatusNotFound, Code: "PLACEMENT_API_NOT_DEPLOYED",
	Message: "The selected SA2 environment does not provide this job or application API."}

// Module holds the hand-written jobs, applications and interview-registrations
// commands and the groups
// generated from the contract (referrals, bd, proxy and job-archive).
var Module = app.Module{Commands: append([]app.Command{
	{
		Path:     "jobs",
		Overview: "  jobs                                  Find and maintain job postings, read job market data",
		Help:     jobsHelp,
		Operations: map[string]app.Confirmation{
			"list":            app.Direct,
			"total":           app.Direct,
			"student-jobs":    app.Direct,
			"market":          app.Direct,
			"reminders":       app.Direct,
			"schema":          app.Direct,
			"create":          app.FlagConfirmation,
			"expire":          app.FlagConfirmation,
			"unable-to-apply": app.FlagConfirmation,
		},
		Parser: app.ConfirmationParser(parseJobs),
	},
	{
		Path:     "applications",
		Overview: "  applications                          Track job applications and change their status",
		Help:     applicationsHelp,
		Operations: map[string]app.Confirmation{
			"list":     app.Direct,
			"history":  app.Direct,
			"emails":   app.Direct,
			"schema":   app.Direct,
			"status":   app.FlagConfirmation,
			"rollback": app.FlagConfirmation,
		},
		Parser: app.ConfirmationParser(parseApplications),
	},
	interviewsCommand,
}, generatedCommands()...)}

const jobsHelp = `sa2 jobs list --type direct|proxy|referral|bd [--keyword TEXT] [--company NAME[,NAME...]]
               [--title TITLE[,TITLE...]] [--category NAME[,NAME...]] [--country CC] [--location TEXT]
               [--job-type full-time|internship|part-time] [--work-mode onsite|remote|hybrid|both|na]
               [--level entry_level|mid_level|senior_level] [--status active|inactive|expired]
               [--bd-kind standard|guaranteed] [--job-ids ID[,ID...]] [--student-id ID]
               [--from DATE] [--to DATE] [--sort FIELD] [--order asc|desc] [--page N] [--page-size 1-100] [--full]
sa2 jobs total --type direct|proxy|referral|bd [the same filters as list]
sa2 jobs student-jobs --student-id ID
sa2 jobs market [--period YYYY-MM] [--title-key KEY]
sa2 jobs reminders
sa2 jobs create --input FILE [--confirm]
sa2 jobs expire --id ID --type direct|proxy|referral|bd [--application-id ID] [--confirm]
sa2 jobs unable-to-apply --id ID --type direct|proxy|referral|bd [--confirm]
sa2 jobs schema

list returns all fields from the API. --full is accepted for compatibility. --student-id on list leaves out jobs
the student already applied to. student-jobs returns the job IDs already linked to a student.
Writes preview by default. Repeat the command with --confirm to commit.
`

const applicationsHelp = `sa2 applications list [--type direct|proxy|referral|bd] [--status STATUS[,STATUS...]]
               [--student-id ID[,ID...]] [--student-name TEXT] [--scope mine|all] [--keyword TEXT]
               [--company TEXT] [--job-title TEXT] [--job-id ID] [--mentor-id ID]
               [--from DATE --to DATE [--date-field recommendedAt|updatedAt|statusChangedAt|currentStatusAt]
               [--timezone ZONE]] [--sort FIELD] [--order asc|desc] [--page N] [--page-size 1-100] [--full]
sa2 applications history --id ID
sa2 applications emails --id ID
sa2 applications status --id ID --student-id ID --status STATUS [--from-status STATUS] [--time RFC3339]
               [--comments TEXT] [--contract-id ID] [--interview-at RFC3339 --interview-timezone ZONE]
               [--input FILE] [--confirm]
sa2 applications rollback --id ID --student-id ID [--from-status STATUS] [--reason TEXT] [--mentor-id ID] [--confirm]
sa2 applications schema

status and rollback look up the application among the student's applications and preview the
change. Pass --from-status with the status shown in the preview so that the commit stops if the
application changed in the meantime. --input adds other request fields; see applications schema.
mentor_assigned has its own assignment flow and cannot be set with status.
Interview results of a registration the user can open are recorded with interview-registrations;
status refuses them with USE_INTERVIEW_REGISTRATIONS. BD and mentors keep recording them here.
`
