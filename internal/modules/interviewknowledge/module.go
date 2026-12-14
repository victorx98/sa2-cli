package interviewknowledge

import (
	"net/http"

	"github.com/victorx98/sa2-cli/internal/app"
)

const base = "/api/interview-knowledge"

const (
	get  = http.MethodGet
	post = http.MethodPost
)

// The experience search ignores the question filters that the question and
// material searches take.
var experienceFilters = []string{"page", "pageSize", "keyword", "companies", "jobCategories", "jobDirectionIds",
	"jobTitleIds", "normalizedLevels", "employmentTypes", "roundTypes", "roundPositions", "interviewStages",
	"sourceGrades", "uploaderIds", "sourceFormats", "interviewDateFrom", "interviewDateTo", "years", "knowledgeTypes"}

var (
	sourceID      = map[string]string{"id": "source-id"}
	experienceID  = map[string]string{"id": "experience-id"}
	applicationID = map[string]string{"id": "application-id"}
	studentID     = map[string]string{"id": "student-id"}
)

var knowledgeGroup = &group{
	name:     "interview-knowledge",
	overview: "  interview-knowledge                   Interview knowledge: experiences, questions, prep packs",
	specs: map[string]*spec{
		"facets":              {method: get, path: base + "/facets"},
		"experiences":         {method: get, path: base + "/experiences", only: experienceFilters},
		"experience":          {method: get, path: base + "/experiences/{id}", flags: experienceID},
		"questions":           {method: get, path: base + "/questions"},
		"materials":           {method: get, path: base + "/materials"},
		"material":            {method: get, path: base + "/materials/{id}", flags: sourceID},
		"sources":             {method: get, path: base + "/sources", only: []string{"page", "pageSize"}},
		"media-url":           {method: get, path: base + "/sources/{id}/media-url", flags: sourceID},
		"application-uploads": {method: get, path: base + "/application-uploads"},
		// The export reads matching questions without answers; it changes nothing.
		"export":     {method: post, path: base + "/exports", input: jsonInput},
		"prep-pack":  {method: get, path: base + "/applications/{id}/prep-packs/latest", flags: applicationID},
		"weaknesses": {method: get, path: base + "/students/{id}/weaknesses", flags: studentID},
		"generate-prep-pack": {method: post, path: base + "/applications/{id}/prep-packs", write: true,
			input: optionalJSON, flags: applicationID,
			note: "Saves a new prep pack version for this interview from the recent interview questions and the student's weak points."},
	},
}

// Module registers the read-only interview knowledge commands.
var Module = app.Module{Commands: []app.Command{knowledgeGroup.prepare()}}
