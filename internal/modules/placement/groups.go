package placement

import (
	"net/http"

	"github.com/victorx98/sa2-cli/internal/app"
)

const (
	get, post, patch, put, del = http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodPut, http.MethodDelete

	referralCompanies = "/api/placement/referral-companies"
	referralCompany   = referralCompanies + "/{id}"
	bdJobs            = "/api/placement/bd-jobs"
	registrations     = "/api/placement/bd-company-registrations"
	registration      = registrations + "/{id}"
	proxyStudents     = "/api/proxy-students"
	proxyStudent      = proxyStudents + "/{studentId}"
	questionnaire     = proxyStudent + "/questionnaires/{questionnaireId}"
	grid              = "/api/proxy-students-grid"
	permission        = "/api/proxy-permission"
	counselorStudents = permission + "/counselors/{counselorId}/students"
	proxyApplications = "/api/placement/applications/proxy"
	applicationAudit  = applicationsQuery + "/{applicationId}/history"
	archive           = "/api/admin/job-archive"
)

var referralsGroup = &group{
	name:     "referrals",
	overview: "  referrals                             Referral companies, recommendations and mentor assignment",
	specs: map[string]*spec{
		"companies list":          {method: get, path: referralCompanies},
		"companies get":           {method: get, path: referralCompany},
		"companies create":        {method: post, path: referralCompanies, write: true, input: jsonInput},
		"companies update":        {method: patch, path: referralCompany, write: true, input: jsonInput, read: referralCompany},
		"companies delete":        {method: del, path: referralCompany, write: true, read: referralCompany, note: "Removes the referral company from every referral list."},
		"companies mentor-add":    {method: post, path: referralCompany + "/mentors", write: true, input: jsonInput, read: referralCompany},
		"companies mentor-update": {method: patch, path: referralCompany + "/mentors/{mentorLinkId}", write: true, input: jsonInput, read: referralCompany},
		"companies mentor-remove": {method: del, path: referralCompany + "/mentors/{mentorLinkId}", write: true, read: referralCompany},
		"precheck":                {method: get, path: "/api/query/placement/referrals/recommendations/precheck"},
		"recommend": {method: post, path: "/api/placement/referrals/recommendations/batch", write: true, input: jsonInput,
			note: "Creates a referral application for every student and job in one transaction. Run precheck first; duplicates fail the whole batch."},
		"manual": {method: post, path: "/api/placement/referrals/manual", write: true, input: jsonInput,
			note: "Creates a submitted referral application. This consumes the student's referral entitlement and starts mentor billing."},
		"virtual-job-link": {method: post, path: "/api/placement/referrals/manual/virtual-job-link"},
		"assign-mentor": {method: patch, path: "/api/placement/referrals/{applicationId}/mentor", write: true, input: jsonInput, read: applicationAudit,
			note: "Assigns the mentor and sets the application to mentor_assigned."},
		"access": {method: patch, path: "/api/students/{studentId}/profile/referral-record-access", write: true, input: jsonInput,
			note: "Changes which referral records the student sees and the automatic referral recommendations."},
		"access-recommend": {method: post, path: "/api/students/{studentId}/profile/referral-record-access/batch-recommend", write: true,
			note: "Recommends the newest matching active referral jobs to the student."},
	},
}

var bdGroup = &group{
	name:     "bd",
	overview: "  bd                                    BD and guaranteed jobs, company registrations, BD recommendations",
	specs: map[string]*spec{
		"jobs create":   {method: post, path: bdJobs, write: true, input: jsonInput},
		"jobs update":   {method: patch, path: bdJobs + "/{jobId}", write: true, input: jsonInput},
		"jobs delete":   {method: del, path: bdJobs + "/{jobId}", write: true, note: "Deletes the BD job for every student and counselor."},
		"jobs activate": {method: patch, path: bdJobs + "/{jobId}/activate", write: true, note: "Lists the BD job again."},
		"jobs expire":   {method: patch, path: bdJobs + "/{jobId}/expire", write: true, note: "Takes the BD job off the list for every student."},
		"jobs students": {method: get, path: bdJobs + "/{jobId}/matching-students"},
		"parse-jd":      {method: post, path: bdJobs + "/parse-jd", input: fileInput},
		"analyze":       {method: post, path: bdJobs + "/analyze", input: fileOrJSON},
		"recommend": {method: post, path: bdJobs + "/recommendations/batch", write: true, input: jsonInput,
			note: "Recommends the BD job to every listed student."},
		"assign": {method: patch, path: "/api/placement/bd-applications/{applicationId}/mentor", write: true, input: jsonInput,
			read: "/api/query/placement/bd-applications/{applicationId}/assignment-context",
			note: "Assigns the responsible BD, binds the contract and the resume, and sets the application to mentor_assigned."},
		"assignment-context":             {method: get, path: "/api/query/placement/bd-applications/{applicationId}/assignment-context"},
		"analytics":                      {method: get, path: "/api/query/placement/bd-analytics"},
		"analytics-details":              {method: get, path: "/api/query/placement/bd-analytics/details"},
		"registrations list":             {method: get, path: registrations},
		"registrations get":              {method: get, path: registration},
		"registrations jobs":             {method: get, path: registration + "/jobs"},
		"registrations create":           {method: post, path: registrations, write: true, input: jsonInput},
		"registrations create-with-jobs": {method: post, path: registrations + "/with-jobs", write: true, input: jsonInput},
		"registrations update": {method: patch, path: registration, write: true, input: jsonInput, read: registration,
			note: "Also copies the company fields to its guaranteed jobs."},
		"registrations status": {method: patch, path: registration + "/status", write: true, input: jsonInput, read: registration,
			note: "Taking a company offline expires its listed guaranteed jobs; listing it again does not restore them."},
		"registrations delete": {method: del, path: registration, write: true, read: registration},
		"registrations parse":  {method: post, path: registrations + "/parse", input: fileInput},
	},
}

var proxyGroup = &group{
	name:     "proxy",
	overview: "  proxy                                 Proxy students, questionnaires, settings, permissions and applications",
	specs: map[string]*spec{
		"students list":                     {method: get, path: proxyStudents},
		"students get":                      {method: get, path: proxyStudent},
		"students pending-questionnaire":    {method: get, path: proxyStudents + "/pending-questionnaire"},
		"students unassigned":               {method: get, path: proxyStudents + "/unassigned-daitou"},
		"students unassigned-questionnaire": {method: get, path: proxyStudents + "/unassigned-daitou/{studentId}/questionnaire"},
		"grid query":                        {method: post, path: grid + "/query", input: optionalJSON},
		"grid views":                        {method: get, path: grid + "/views"},
		"grid view-create":                  {method: post, path: grid + "/views", write: true, input: jsonInput},
		"grid view-update":                  {method: patch, path: grid + "/views/{viewId}", write: true, input: jsonInput},
		"grid view-delete":                  {method: del, path: grid + "/views/{viewId}", write: true},
		"grid people":                       {method: get, path: grid + "/people-options"},
		"grid teacher-load":                 {method: get, path: grid + "/teacher-load"},
		"grid cell": {method: patch, path: grid + "/{studentId}/cell", write: true, input: jsonInput, read: proxyStudent,
			note: "Changes one field of the proxy student, such as the assigned proxy teacher."},
		"questionnaires list":        {method: get, path: proxyStudent + "/questionnaires"},
		"questionnaires get":         {method: get, path: questionnaire},
		"questionnaires update":      {method: patch, path: questionnaire, write: true, input: jsonInput, read: questionnaire},
		"questionnaires file-add":    {method: post, path: questionnaire + "/files", write: true, input: jsonInput, read: questionnaire},
		"questionnaires file-remove": {method: del, path: questionnaire + "/files/{fileId}", write: true, read: questionnaire},
		"settings status": {method: patch, path: "/api/students/proxyStatus", write: true, input: jsonInput,
			note: "Turns proxy service on or off for every listed student."},
		"settings quota": {method: patch, path: "/api/students/proxyWeeklyQuota", write: true, input: jsonInput,
			note: "Changes the weekly proxy application quota of every listed student."},
		"settings record-access": {method: patch, path: "/api/students/{studentId}/profile/proxy-record-access", write: true, input: jsonInput,
			read: proxyStudent, note: "Changes which proxy records the student sees."},
		"settings external-access": {method: patch, path: "/api/students/{studentId}/profile/external-proxy-record-access", write: true,
			input: jsonInput, read: proxyStudent, note: "Controls whether external proxy agencies see the records of this contract."},
		"permissions accounts": {method: get, path: permission + "/accounts", redact: true},
		"permissions account-update": {method: put, path: permission + "/accounts/{userId}", write: true, input: jsonInput, redact: true,
			forbid: []string{"zohoPassword", "saPassword"}},
		"permissions reset-password": {method: post, path: permission + "/reset-password", write: true, secret: "password", ids: "userIds",
			note: "Sets the same new password for every listed proxy counselor account. The password is never printed."},
		"permissions students":       {method: get, path: counselorStudents},
		"permissions students-count": {method: get, path: counselorStudents + "/count"},
		"permissions assign": {method: post, path: counselorStudents, write: true, input: jsonInput, read: counselorStudents + "/count",
			note: "Gives this proxy counselor access to the listed students."},
		"permissions unassign": {method: del, path: counselorStudents, write: true, input: jsonInput, read: counselorStudents + "/count",
			note: "Removes this proxy counselor's access to the listed students."},
		"permissions search": {method: get, path: permission + "/students/search"},
		"applications create": {method: post, path: proxyApplications, write: true, input: jsonInput,
			note: "Creates a proxy application, which consumes one ProxyApplication entitlement of the student."},
		"applications mismatch": {method: post, path: proxyApplications + "/mismatched", write: true, input: jsonInput,
			note: "Records that the job does not match the student, so it is not proposed again."},
		"applications delete": {method: del, path: proxyApplications + "/{applicationId}", write: true, read: applicationAudit,
			note: "Deletes the proxy application and returns its ProxyApplication entitlement to the student."},
		"applications reassign": {method: patch, path: proxyApplications + "/{applicationId}/student", write: true, input: jsonInput,
			read: applicationAudit, note: "Moves the application to another student: one entitlement returns to the current student and one is consumed from the new student."},
		"applications adopt-email": {method: post, path: proxyApplications + "/{applicationId}/adopt-email-suggestion", write: true,
			input: jsonInput, read: applicationsQuery + "/{applicationId}/emails",
			note: "Applies the AI status suggestion of this email as a status change, with the email as evidence."},
		"china action": {method: post, path: "/api/placement/applications/china-actions", write: true, input: jsonInput,
			note: "Creates a direct or proxy record for a domestic China job; proxy records consume entitlement."},
		"china recommend": {method: post, path: "/api/placement/applications/china-recommendations/batch", write: true, input: jsonInput,
			note: "Recommends the domestic China jobs to the proxy student."},
		"stats":             {method: get, path: "/api/query/placement/proxy-stats"},
		"analytics":         {method: get, path: "/api/query/placement/proxy-analytics"},
		"analytics-details": {method: get, path: "/api/query/placement/proxy-analytics/details"},
	},
}

var archiveGroup = &group{
	name:     "job-archive",
	overview: "  job-archive                           Export and clean up expired job records (administrators)",
	specs: map[string]*spec{
		"weeks":       {method: get, path: archive + "/weeks"},
		"table-stats": {method: get, path: archive + "/table-stats"},
		"export": {method: post, path: archive + "/exports", write: true, input: jsonInput,
			note: "Fixes the rows of one category and week for download."},
		"download": {method: get, path: archive + "/exports/{id}/parts/{part}", download: true},
		"mark-saved": {method: post, path: archive + "/exports/{id}/confirm", write: true,
			note: "Records that every part was saved, which allows the rows to be deleted."},
		"delete": {method: post, path: archive + "/exports/{id}/delete", write: true,
			note: "Permanently deletes the next batches of the saved export's rows. Repeat until nothing is left."},
	},
}

func generatedCommands() []app.Command {
	var commands []app.Command
	for _, g := range []*group{referralsGroup, bdGroup, proxyGroup, archiveGroup} {
		commands = append(commands, g.prepare())
	}
	return commands
}
