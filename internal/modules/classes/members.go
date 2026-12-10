package classes

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	cliargs "github.com/victorx98/sa2-cli/internal/platform/args"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

type name struct {
	En string `json:"en"`
	Zh string `json:"zh"`
}

type member struct {
	UserID   string `json:"userId"`
	Name     name   `json:"name"`
	Price    *int   `json:"price,omitempty"`
	Currency string `json:"currency,omitempty"`
	AddedAt  string `json:"addedAt"`
}

type memberList struct {
	ClassID    string   `json:"classId"`
	Students   []member `json:"students"`
	Mentors    []member `json:"mentors"`
	Counselors []member `json:"counselors"`
}

func (c client) classMembers(ctx context.Context, classID, resource string) ([]member, error) {
	var roster memberList
	if err := c.get(ctx, classesPath+"/"+classID+"/"+resource, nil, &roster); err != nil {
		return nil, err
	}
	var records []member
	switch resource {
	case "mentors":
		records = roster.Mentors
	case "counselors":
		records = roster.Counselors
	case "students":
		records = roster.Students
	}
	if roster.ClassID != classID || records == nil || slices.ContainsFunc(records, func(m member) bool {
		return !cliargs.UUID(m.UserID)
	}) {
		return nil, api.ErrInvalidResponse
	}
	return records, nil
}

func findMember(records []member, id string) (member, bool) {
	i := slices.IndexFunc(records, func(m member) bool { return m.UserID == id })
	if i < 0 {
		return member{}, false
	}
	return records[i], true
}

type person struct {
	UserID string  `json:"userId"`
	NameEn *string `json:"nameEn"`
	NameZh *string `json:"nameZh"`
}

func (c client) findPeople(ctx context.Context, resource, text string) ([]person, error) {
	var result []person
	err := c.get(ctx, "/api/"+resource+"/find", url.Values{"text": {text}}, &result)
	if err == nil && (result == nil || slices.ContainsFunc(result, func(p person) bool {
		return !cliargs.UUID(p.UserID)
	})) {
		err = api.ErrInvalidResponse
	}
	return result, err
}

type enrollmentOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type enrollmentCandidate struct {
	ID         string             `json:"id"`
	NameZh     *string            `json:"nameZh"`
	NameEn     *string            `json:"nameEn"`
	IsOwn      bool               `json:"isOwn"`
	Enrolled   *bool              `json:"enrolled"`
	Counselors string             `json:"counselors"`
	Contracts  []enrollmentOption `json:"contracts"`
}

type candidatesPage struct {
	Data       []enrollmentCandidate `json:"data"`
	Total      int                   `json:"total"`
	Page       int                   `json:"page"`
	CanViewAll bool                  `json:"canViewAll"`
}

func (c client) candidates(ctx context.Context, classID string, v map[string]string) (candidatesPage, error) {
	q := queryValues(v, "text", "text", "product-id", "productId", "job-title-id", "jobTitleId",
		"status", "status", "scope", "scope", "page", "page")
	if q.Get("scope") == "" {
		q.Set("scope", "mine")
	}
	var result candidatesPage
	err := c.get(ctx, classesPath+"/"+classID+"/enrollment-candidates", q, &result)
	if err != nil {
		return result, err
	}
	expectedPage := 1
	if requested := v["page"]; requested != "" {
		expectedPage, _ = strconv.Atoi(requested)
	}
	if result.Data == nil || result.Total < 0 || result.Page != expectedPage || len(result.Data) > 20 ||
		q.Get("scope") == "all" && !result.CanViewAll {
		return result, api.ErrInvalidResponse
	}
	for _, entry := range result.Data {
		if !cliargs.UUID(entry.ID) || entry.Enrolled == nil || entry.Contracts == nil || slices.ContainsFunc(entry.Contracts, func(o enrollmentOption) bool {
			return !cliargs.UUID(o.ID)
		}) {
			return result, api.ErrInvalidResponse
		}
	}
	return result, nil
}

func (c client) enrollmentSelection(ctx context.Context, classID string, v map[string]string) (enrollmentCandidate, enrollmentOption, error) {
	page, err := c.candidates(ctx, classID, v)
	if err != nil {
		return enrollmentCandidate{}, enrollmentOption{}, err
	}
	for _, student := range page.Data {
		if student.ID != v["student-id"] {
			continue
		}
		if *student.Enrolled {
			return student, enrollmentOption{}, clierr.New("CLASS_STUDENT_ALREADY_ENROLLED", "The selected student is already enrolled.", 1)
		}
		for _, contract := range student.Contracts {
			if contract.ID == v["contract-id"] {
				return student, contract, nil
			}
		}
		return student, enrollmentOption{}, clierr.New("CLASS_ENROLLMENT_CONTRACT_MISMATCH", "Choose a contract returned for this student.", 1)
	}
	return enrollmentCandidate{}, enrollmentOption{}, clierr.New("CLASS_ENROLLMENT_CANDIDATE_NOT_FOUND",
		"Use classes students candidates and repeat the selection's scope, filters and page.", 1)
}

func (c client) enrollmentProducts(ctx context.Context, classID, text string) (any, error) {
	var result struct {
		Data []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"data"`
	}
	q := url.Values{}
	if text != "" {
		q.Set("text", text)
	}
	err := c.get(ctx, classesPath+"/"+classID+"/enrollment-products", q, &result)
	if err == nil && result.Data == nil {
		err = api.ErrInvalidResponse
	}
	return result, err
}

type memberReceipt struct {
	ClassID     string `json:"classId"`
	MentorID    string `json:"mentorId,omitempty"`
	CounselorID string `json:"counselorId,omitempty"`
	StudentID   string `json:"studentId,omitempty"`
	Added       *bool  `json:"added,omitempty"`
	Removed     *bool  `json:"removed,omitempty"`
}

func (c client) members(ctx context.Context, o options, decision app.Decision) (any, error) {
	v := o.values
	classID := v["class-id"]
	switch o.action {
	case "find":
		return c.findPeople(ctx, o.resource, v["text"])
	case "list":
		roster, err := c.classMembers(ctx, classID, o.resource)
		return map[string]any{"classId": classID, o.resource: roster}, err
	case "products":
		return c.enrollmentProducts(ctx, classID, v["text"])
	case "candidates":
		return c.candidates(ctx, classID, v)
	}
	enrolling := o.resource == "students" && o.action == "add"
	if !enrolling {
		if err := c.checkManagementRole(); err != nil {
			return nil, err
		}
	}
	class, err := c.classDetail(ctx, classID)
	if err != nil {
		return nil, err
	}
	if !enrolling && o.resource != "counselors" {
		if err := c.checkClassCounselor(ctx, classID); err != nil {
			return nil, err
		}
	}

	kind := strings.TrimSuffix(o.resource, "s")
	id := v[kind+"-id"]
	path := classesPath + "/" + classID + "/" + o.resource
	preview := writePreview{Preview: true, Action: "classes " + o.resource + " " + o.action, ClassID: classID}
	var body map[string]any
	method := http.MethodPost
	if enrolling {
		student, contract, err := c.enrollmentSelection(ctx, classID, v)
		if err != nil {
			return nil, err
		}
		body = map[string]any{"studentUserId": id, "contractId": contract.ID}
		preview.Before = map[string]any{"class": class, "studentId": student.ID, "nameZh": student.NameZh,
			"nameEn": student.NameEn, "contract": contract}
		preview.Effects = []string{entitlementEffect(class.Type)}
	} else {
		roster, err := c.classMembers(ctx, classID, o.resource)
		if err != nil {
			return nil, err
		}
		current, exists := findMember(roster, id)
		if o.action == "remove" {
			if !exists {
				return nil, clierr.New("CLASS_MEMBER_NOT_FOUND", "The specified member is absent from this class.", 1)
			}
			preview.Before = map[string]any{"class": class, "member": current}
			preview.Changes = map[string]any{kind + "UserId": id}
			if kind == "mentor" {
				preview.Effects = []string{"Removing the class price can block billing for later sessions with this mentor."}
			}
			if kind == "student" && class.Type != "no_entitlement" {
				preview.Effects = []string{"SA2 releases applicable unconsumed entitlement holds."}
			}
			path += "/" + id
			method = http.MethodDelete
		} else {
			if exists {
				return nil, clierr.New("CLASS_MEMBER_ALREADY_ASSIGNED", "The specified member is already assigned to this class.", 1)
			}
			people, err := c.findPeople(ctx, o.resource, id)
			if err != nil {
				return nil, err
			}
			index := slices.IndexFunc(people, func(p person) bool { return p.UserID == id })
			if index < 0 {
				return nil, clierr.New("CLASS_MEMBER_NOT_FOUND", "The specified user was not returned by the SA2 directory.", 1)
			}
			preview.Before = map[string]any{"class": class, "person": people[index]}
			body = map[string]any{kind + "UserId": id}
			if kind == "mentor" {
				body = writeFields(v, "mentor-id", "mentorUserId", "price", "price")
				body["currency"] = "USD"
				if v["price"] == "0" {
					preview.Effects = []string{"A zero class price blocks mentor billing."}
				}
			}
		}
	}
	if body != nil {
		preview.Changes = body
	}
	return decision.Apply(preview, func() (any, error) {
		var receipt memberReceipt
		err := c.submit(ctx, method, path, body, &receipt)
		returnedID := receipt.StudentID
		switch o.resource {
		case "mentors":
			returnedID = receipt.MentorID
		case "counselors":
			returnedID = receipt.CounselorID
		}
		applied := receipt.Added
		if o.action == "remove" {
			applied = receipt.Removed
		}
		return receipt, checkWrite(err, receipt.ClassID == classID && returnedID == id && applied != nil && *applied,
			classID, "", "Use classes "+o.resource+" list with the original class ID before retrying.")
	})
}

func entitlementEffect(classType string) string {
	switch classType {
	case "no_entitlement":
		return "This class does not deduct student entitlements."
	case "internal_hours", "external_hours":
		return "SA2 applies the selected contract's mentoring-hour holds to applicable class sessions."
	default:
		return "SA2 holds Class entitlement on the selected contract for the remaining class hours."
	}
}
