package records

import (
	"net/http"

	"github.com/victorx98/sa2-cli/internal/app"
)

const (
	get, post, patch, put, del = http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodPut, http.MethodDelete

	myStudents     = "/api/my-students"
	student        = "/api/students/{studentId}"
	profile        = student + "/profile"
	serviceRecords = student + "/service-records"
	incentives     = serviceRecords + "/contracts/{contractId}/incentive-applications"
	chats          = student + "/feishu-chats"
	chat           = chats + "/{id}"
	aiProfile      = "/api/intelligence/students/{studentId}/profile"
	merges         = "/api/admin/student-merges"

	unrecalled = " Feishu messages cannot be recalled."
)

// A chat binding ID is the SA2 record of a bound group, not the Feishu chat ID.
var bindingID = map[string]string{"id": "binding-id"}

var tableGroup = &group{
	name: "students table",
	specs: map[string]*spec{
		"fields":         {method: get, path: myStudents + "/fields"},
		"people-options": {method: get, path: myStudents + "/people-options"},
		"query":          {method: post, path: myStudents + "/query", input: optionalJSON},
		"views":          {method: get, path: myStudents + "/views"},
		"default-view":   {method: get, path: myStudents + "/views/default"},
		"status-summary": {method: get, path: "/api/students/listOfCounselorView/statusSummary"},
	},
}

var profileGroup = &group{
	name: "students profile",
	specs: map[string]*spec{
		"get": {method: get, path: profile},
		"update": {method: put, path: profile, write: true, input: jsonInput, read: profile,
			note: "Changes only the sections and fields in the body. counselorRoles reassigns the counselors on the student's contracts. Only administrators can change nameZh or nameEn."},
		"countries": {method: patch, path: profile + "/job-seeking-countries", write: true, input: jsonInput, read: profile,
			note: "Replaces the student's job-seeking countries and regions."},
		"add-job-title": {method: put, path: profile + "/job-titles/{jobTitleId}", write: true, read: profile},
		"rename": {method: patch, path: "/api/students/{id}/name", write: true, input: jsonInput,
			read: "/api/students/{id}/profile", flags: map[string]string{"id": "student-id"},
			note: "Administrators only."},
	},
}

var recordsGroup = &group{
	name: "students records",
	specs: map[string]*spec{
		"get": {method: get, path: serviceRecords},
		"basic-info": {method: patch, path: serviceRecords + "/basic-info", write: true, input: jsonInput,
			read: serviceRecords},
		"email": {method: patch, path: serviceRecords + "/email", write: true, input: jsonInput, read: serviceRecords,
			note: "Changes the login email and the profile email together. The student signs in with the new email from now on."},
		"job-preferences": {method: patch, path: serviceRecords + "/job-preferences", write: true, input: jsonInput,
			read: serviceRecords},
		"identity": {method: put, path: serviceRecords + "/identity-document", write: true, input: jsonInput,
			read: serviceRecords},
		"costs":               {method: get, path: serviceRecords + "/costs"},
		"closing-surveys":     {method: get, path: serviceRecords + "/closing-surveys"},
		"monthly-reports":     {method: get, path: serviceRecords + "/feishu-monthly-reports"},
		"application-stats":   {method: get, path: serviceRecords + "/application-stats"},
		"application-records": {method: get, path: serviceRecords + "/application-stats/records"},
	},
}

var offersGroup = &group{
	name: "students offers",
	specs: map[string]*spec{
		"add": {method: post, path: serviceRecords + "/offers", write: true, input: jsonInput, read: serviceRecords},
		"update": {method: patch, path: serviceRecords + "/offers/{offerId}", write: true, input: jsonInput,
			read: serviceRecords, note: "A new offer type or contract gives the offer the next number there."},
		"delete": {method: del, path: serviceRecords + "/offers/{offerId}", write: true, read: serviceRecords,
			note: "Deletes the offer. Its files stay in the student's files."},
	},
}

var incentivesGroup = &group{
	name: "students incentives",
	specs: map[string]*spec{
		"list": {method: get, path: incentives},
		"apply": {method: post, path: incentives, write: true, input: jsonInput, read: incentives,
			note: "Adds a row to the 出口 or 背提 table of the Feishu incentive base and saves the dates, passport number and plan link it carries."},
		"revoke": {method: post, path: incentives + "/{incentiveType}/revoke", write: true, read: incentives,
			note: "Re-enables the incentive button. The row in the Feishu incentive base stays."},
	},
}

var feishuGroup = &group{
	name: "students feishu",
	specs: map[string]*spec{
		"list":       {method: get, path: chats},
		"candidates": {method: get, path: chats + "/candidates"},
		"members":    {method: get, path: chats + "/members"},
		"bind": {method: post, path: chats, write: true, input: jsonInput, read: chats,
			note: "Mira posts this student's reports and digests to the bound group."},
		"update": {method: patch, path: chat, write: true, input: jsonInput, read: chats, flags: bindingID},
		"unbind": {method: del, path: chat, write: true, read: chats, flags: bindingID,
			note: "Mira stops posting to this group for the student."},
		"test-message": {method: post, path: chat + "/test-message", write: true, read: chats, flags: bindingID,
			note: "Posts a 'Mira joined this group' card to the group." + unrecalled},
		"monthly-report": {method: get, path: chats + "/monthly-report"},
		"send-monthly-report": {method: post, path: chats + "/monthly-report", write: true, input: jsonInput,
			read: chats + "/monthly-report", readQuery: []string{"period"},
			note: "Posts the monthly report card to the student's default group." + unrecalled},
		"send-referral-digest": {method: post, path: chats + "/referral-digest", write: true, read: chats,
			note: "Posts the referral digest of the past 7 days to the student's default group now." + unrecalled},
		"send-application-digest": {method: post, path: chats + "/direct-application-digest", write: true, read: chats,
			note: "Posts last week's 海投 report to the student's default group now." + unrecalled},
	},
}

var aiProfileGroup = &group{
	name: "students ai-profile",
	specs: map[string]*spec{
		"get":       {method: get, path: aiProfile},
		"overview":  {method: get, path: aiProfile + "/overview"},
		"radar":     {method: get, path: aiProfile + "/radar"},
		"snapshots": {method: get, path: aiProfile + "/snapshots"},
		"refresh": {method: post, path: aiProfile + "/refresh", write: true,
			note: "Recomputes the profile from the student's latest records."},
		"create-snapshot": {method: post, path: aiProfile + "/snapshots", write: true,
			note: "Saves the current profile as an on-demand snapshot."},
	},
}

var mergeGroup = &group{
	name: "students merge",
	specs: map[string]*spec{
		"preview": {method: post, path: merges + "/preview", input: jsonInput},
		"execute": {method: post, path: merges + "/execute", write: true, input: jsonInput,
			note: "Moves the secondary student's records to the primary student and deletes the secondary student. This cannot be undone. Administrators only."},
	},
}

// Commands returns the generated student record command groups.
func Commands() []app.Command {
	groups := []*group{tableGroup, profileGroup, recordsGroup, offersGroup, incentivesGroup, feishuGroup,
		aiProfileGroup, mergeGroup}
	commands := make([]app.Command, 0, len(groups))
	for _, g := range groups {
		commands = append(commands, g.prepare())
	}
	return commands
}
