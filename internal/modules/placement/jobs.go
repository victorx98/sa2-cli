package placement

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/args"
	"github.com/victorx98/sa2-cli/internal/platform/catalog"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

func parseJobs(argv []string) (app.Invocation, error) {
	if len(argv) == 0 || isHelp(argv[0]) {
		return app.Invocation{}, flag.ErrHelp
	}
	o := options{group: "jobs", action: argv[0], query: url.Values{}}
	var err error
	switch o.action {
	case "list", "total":
		err = o.parseJobSearch(argv[1:])
	case "student-jobs":
		flags := newFlags()
		flags.StringVar(&o.studentID, "student-id", "", "")
		if err = parseFlags(flags, argv[1:]); err == nil {
			err = uuid("student-id", o.studentID, true)
		}
	case "market":
		flags := newFlags()
		month := flags.String("period", "", "")
		flags.StringVar(&o.titleKey, "title-key", "", "")
		if err = parseFlags(flags, argv[1:]); err == nil {
			switch {
			case *month != "" && !period.MatchString(*month):
				err = invalid("period", "YYYY-MM")
			case o.titleKey != "" && !titleKey.MatchString(o.titleKey):
				err = invalid("title-key", "a titleKey from jobs market")
			}
			setIf(o.query, "period", *month)
		}
	case "reminders":
		err = parseFlags(newFlags(), argv[1:])
		o.query.Set("sourceType", "bd")
	case "schema":
		if err = parseFlags(newFlags(), argv[1:]); err == nil {
			return local(func() (any, error) { return catalog.PlacementRequestBody(http.MethodPost, jobPositions) }), nil
		}
	case "create":
		flags := newFlags()
		input := flags.String("input", "", "")
		flags.BoolVar(&o.confirm, "confirm", false, "")
		if err = parseFlags(flags, argv[1:]); err == nil {
			o.body, err = jobDraft(*input)
		}
	case "expire", "unable-to-apply":
		flags := newFlags()
		flags.StringVar(&o.id, "id", "", "")
		flags.StringVar(&o.appType, "type", "", "")
		if o.action == "expire" {
			flags.StringVar(&o.applicationID, "application-id", "", "")
		}
		flags.BoolVar(&o.confirm, "confirm", false, "")
		if err = parseFlags(flags, argv[1:]); err == nil {
			err = firstError(uuid("id", o.id, true), required("type", o.appType, applicationTypes),
				uuid("application-id", o.applicationID, false))
		}
	default:
		return app.Invocation{}, clierr.Argument
	}
	if err != nil {
		return app.Invocation{}, err
	}
	return o.bind(), nil
}

func (o *options) parseJobSearch(argv []string) error {
	flags := newFlags()
	var keyword, companies, titles, categories, country, location, jobType, workMode, level, status, bdKind,
		jobIDs, from, to, sort, order string
	page, size := 1, 20
	flags.StringVar(&o.appType, "type", "", "")
	flags.StringVar(&keyword, "keyword", "", "")
	flags.StringVar(&companies, "company", "", "")
	flags.StringVar(&titles, "title", "", "")
	flags.StringVar(&categories, "category", "", "")
	flags.StringVar(&country, "country", "", "")
	flags.StringVar(&location, "location", "", "")
	flags.StringVar(&jobType, "job-type", "", "")
	flags.StringVar(&workMode, "work-mode", "", "")
	flags.StringVar(&level, "level", "", "")
	flags.StringVar(&status, "status", "", "")
	flags.StringVar(&bdKind, "bd-kind", "", "")
	flags.StringVar(&jobIDs, "job-ids", "", "")
	flags.StringVar(&o.studentID, "student-id", "", "")
	flags.StringVar(&from, "from", "", "")
	flags.StringVar(&to, "to", "", "")
	if o.action == "list" {
		flags.StringVar(&sort, "sort", "", "")
		flags.StringVar(&order, "order", "", "")
		flags.IntVar(&page, "page", 1, "")
		flags.IntVar(&size, "page-size", 20, "")
		flags.BoolVar(&o.full, "full", false, "")
	}
	if err := parseFlags(flags, argv); err != nil {
		return err
	}
	companyList, err1 := list("company", companies, nil)
	titleList, err2 := list("title", titles, nil)
	categoryList, err3 := list("category", categories, nil)
	idList, err4 := list("job-ids", jobIDs, args.UUID)
	err := firstError(err1, err2, err3, err4,
		required("type", o.appType, applicationTypes), text("keyword", keyword, 200), text("location", location, 200),
		oneOf("job-type", jobType, jobTypes), oneOf("work-mode", workMode, workModes), oneOf("level", level, levels),
		oneOf("status", status, jobStatuses), oneOf("bd-kind", bdKind, bdKinds), oneOf("order", order, orders),
		uuid("student-id", o.studentID, false), date("from", from), date("to", to))
	if err == nil && country != "" && !countryCode.MatchString(country) {
		err = invalid("country", "a two-letter upper-case country code")
	}
	if err == nil && sort != "" && !fieldName.MatchString(sort) {
		err = invalid("sort", "a field name such as createdAt")
	}
	if err == nil && bdKind != "" && o.appType != "bd" {
		err = invalid("bd-kind", "standard or guaranteed together with --type bd")
	}
	if err == nil && o.action == "list" {
		err = paging(o.query, page, size)
	}
	if err != nil {
		return err
	}
	q := o.query
	q.Set("jobApplicationType", o.appType)
	setIf(q, "keyword", keyword)
	setAll(q, "companies", companyList)
	setAll(q, "jobTitles", titleList)
	setAll(q, "jobCategories", categoryList)
	setIf(q, "countryCode", country)
	setIf(q, "location", location)
	setIf(q, "jobType", jobType)
	setIf(q, "workMode", workMode)
	setIf(q, "level", level)
	setIf(q, "status", status)
	setIf(q, "bdJobKind", bdKind)
	setAll(q, "jobIds", idList)
	setIf(q, "studentId", o.studentID)
	setIf(q, "startDate", from)
	setIf(q, "endDate", to)
	setIf(q, "sortField", sort)
	setIf(q, "sortDirection", order)
	return nil
}

// jobDraft checks the fields the job-positions API requires before preview.
func jobDraft(path string) (map[string]any, error) {
	if path == "" {
		return nil, invalid("input", "a JSON file with the new job; see jobs schema")
	}
	body, err := readInput(path)
	if err != nil {
		return nil, err
	}
	schema, err := catalog.PlacementRequestBody(http.MethodPost, jobPositions)
	if err != nil {
		return nil, err
	}
	if err := checkFields(body, object(schema).fields("properties")); err != nil {
		return nil, err
	}
	for _, key := range []string{"jobTitle", "companyName"} {
		if value, _ := body[key].(string); strings.TrimSpace(value) == "" {
			return nil, clierr.New("INVALID_ARGUMENT", fmt.Sprintf("The new job needs a non-empty %q.", key), 2)
		}
	}
	if source, _ := body["source"].(string); source != "web" && source != "bd" {
		return nil, clierr.New("INVALID_ARGUMENT", `The new job needs "source" set to "web" or "bd".`, 2)
	}
	return body, nil
}

func (c client) jobs(ctx context.Context, o options, decision app.Decision) (any, error) {
	switch o.action {
	case "list":
		var page listPage
		if err := c.get(ctx, jobsQuery, o.query, &page); err != nil {
			return nil, err
		}
		return page.output("jobs", project(page.Data, jobFields, o.full)), nil
	case "total":
		var total struct {
			Total int `json:"total"`
		}
		err := c.get(ctx, jobsTotal, o.query, &total)
		return map[string]any{"type": o.appType, "total": total.Total}, err
	case "student-jobs":
		return c.studentJobs(ctx, o.studentID)
	case "market":
		var result any
		path := marketStats + "/overview"
		if o.titleKey != "" {
			path = marketStats + "/titles/" + url.PathEscape(o.titleKey)
		}
		err := c.get(ctx, path, o.query, &result)
		return result, err
	case "reminders":
		var result []any
		err := c.get(ctx, reminders, o.query, &result)
		return map[string]any{"reminders": result}, err
	case "create":
		preview := map[string]any{"action": "create job", "submitted": false, "job": o.body}
		return decision.Apply(preview, func() (any, error) {
			var job map[string]any
			if err := c.write(ctx, http.MethodPost, jobPositions, nil, o.body, &job); err != nil {
				return nil, err
			}
			return map[string]any{"submitted": true, "job": pick(job, jobFields)}, nil
		})
	}
	return c.markJob(ctx, o, decision)
}

// markJob previews and commits expiring a job or marking it as unable to apply.
func (c client) markJob(ctx context.Context, o options, decision app.Decision) (any, error) {
	query := url.Values{"jobApplicationType": {o.appType}, "jobIds": {o.id}, "page": {"1"}, "pageSize": {"1"}}
	var page listPage
	if err := c.get(ctx, jobsQuery, query, &page); err != nil {
		return nil, err
	}
	if len(page.Data) == 0 {
		return nil, clierr.New("JOB_NOT_FOUND", "No active job of this type has this ID. Check the ID and --type with jobs list.", 1)
	}
	current := pick(page.Data[0], jobFields)
	path := jobPositions + "/" + o.id + "/" + o.action
	var query2 url.Values
	if o.applicationID != "" {
		query2 = url.Values{"applicationId": {o.applicationID}}
	}
	preview := map[string]any{"action": strings.ReplaceAll(o.action, "-", " "), "submitted": false, "job": current}
	return decision.Apply(preview, func() (any, error) {
		var job map[string]any
		if err := c.write(ctx, http.MethodPatch, path, query2, nil, &job); err != nil {
			return nil, err
		}
		return map[string]any{"submitted": true, "job": pick(job, jobFields)}, nil
	})
}

func (c client) studentJobs(ctx context.Context, studentID string) (any, error) {
	result := map[string]any{"studentId": studentID}
	for _, source := range []struct{ key, path string }{
		{"placementJobIds", applicationsQuery + "/student-job-ids"},
		{"recommendedJobIds", applicationsQuery + "/recommended-job-ids"},
		{"notInterestedJobIds", applicationsQuery + "/not-interested-job-ids"},
	} {
		var ids struct {
			Data []string `json:"data"`
		}
		if err := c.get(ctx, source.path, url.Values{"studentId": {studentID}}, &ids); err != nil {
			return nil, err
		}
		if ids.Data == nil {
			ids.Data = []string{}
		}
		result[source.key] = ids.Data
	}
	return result, nil
}

func required(option, value string, allowed []string) error {
	if value == "" {
		return invalid(option, strings.Join(allowed, ", "))
	}
	return oneOf(option, value, allowed)
}

func firstError(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
