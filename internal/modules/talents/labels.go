package talents

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

// Dimension labels are presentation data. Keep IDs in the request and private plan.
var dimensionPaths = map[string]string{
	"schoolId": "/api/talents/colleges", "majorId": "/api/talents/majors",
	"companyId": "/api/reference/companies", "companyIds": "/api/reference/companies",
	"companyIndustryId": "/api/talents/work/industries", "industryId": "/api/talents/work/industries",
	"jobCategoryId": "/api/talents/work/job-categories", "jobTitleId": "/api/talents/work/job-titles",
	"referralJobTitles": "/api/talents/work/job-titles",
}
var dimensionNameFields = map[string][2]string{
	"schoolId":          {"schoolNameZh", "schoolNameEn"},
	"majorId":           {"majorNameZh", "majorNameEn"},
	"companyId":         {"companyNameZh", "companyNameEn"},
	"companyIndustryId": {"companyIndustryNameZh", "companyIndustryNameEn"},
	"industryId":        {"industryNameZh", "industryNameEn"},
	"jobTitleId":        {"jobTitleNameZh", "jobTitleNameEn"},
}

func enrichChangeLabels(ctx context.Context, e app.Env, before any, changes []change) error {
	old, _ := before.(map[string]any)
	cache := map[string]string{}
	for i := range changes {
		c := &changes[i]
		if _, ok := dimensionPaths[c.Field]; !ok {
			continue
		}
		label, err := displayDimension(ctx, e, c.Field, c.Old, old, cache)
		if err != nil {
			return err
		}
		c.OldDisplay = label
		label, err = displayDimension(ctx, e, c.Field, c.New, nil, cache)
		if err != nil {
			return err
		}
		c.NewDisplay = label
	}
	return nil
}
func displayDimension(ctx context.Context, e app.Env, field string, value any, old map[string]any, cache map[string]string) (string, error) {
	if value == nil || value == "无" || value == "未返回" {
		return cell(value), nil
	}
	switch ids := value.(type) {
	case string:
		if ids == "" {
			return "无", nil
		}
		if old != nil && old[field] == ids {
			if label := localDimensionLabel(ids, field, old); label != "" {
				return label, nil
			}
		}
		return lookupDimension(ctx, e, field, ids, cache)
	case []any:
		if len(ids) == 0 {
			return "无", nil
		}
		parts := make([]string, 0, len(ids))
		for _, item := range ids {
			label, err := displayDimension(ctx, e, field, item, nil, cache)
			if err != nil {
				return "", err
			}
			parts = append(parts, label)
		}
		return strings.Join(parts, "；"), nil
	default:
		return "", clierr.Argument
	}
}
func localDimensionLabel(id, field string, old map[string]any) string {
	fields, ok := dimensionNameFields[field]
	if !ok {
		return ""
	}
	zh := nameValue(old[fields[0]])
	en := nameValue(old[fields[1]])
	if zh == "" && en == "" {
		return ""
	}
	return bilingual(id, zh, en)
}
func lookupDimension(ctx context.Context, e app.Env, field, id string, cache map[string]string) (string, error) {
	key := field + ":" + id
	if label := cache[key]; label != "" {
		return label, nil
	}
	path := dimensionPaths[field]
	var response any
	call := api.Call{Method: http.MethodGet, Path: path}
	if strings.HasPrefix(path, "/api/reference/") {
		call.Path += "/" + id
	} else {
		call.Query = url.Values{"id": {id}}
	}
	if err := e.API.Call(ctx, e.Origin, e.Token, call, &response); err != nil {
		return "", err
	}
	var row map[string]any
	switch data := response.(type) {
	case []any:
		for _, item := range data {
			if candidate, ok := item.(map[string]any); ok && candidate["id"] == id {
				row = candidate
				break
			}
		}
	case map[string]any:
		if wrapped, ok := data["data"].(map[string]any); ok {
			data = wrapped
		}
		if items, ok := data["data"].([]any); ok {
			for _, item := range items {
				if candidate, ok := item.(map[string]any); ok && candidate["id"] == id {
					row = candidate
					break
				}
			}
		} else if data["id"] == id {
			row = data
		}
	}
	if row == nil {
		return "", clierr.New("DIMENSION_LABEL_UNAVAILABLE", fmt.Sprintf("Cannot resolve Chinese/English names for %s %s; preview was not created.", field, id), 1)
	}
	zh := nameValue(row["nameZh"])
	en := nameValue(row["nameEn"])
	if zh == "" {
		zh = nameValue(row["name_zh"])
	}
	if en == "" {
		en = nameValue(row["name_en"])
	}
	if zh == "" && en == "" {
		return "", clierr.New("DIMENSION_LABEL_UNAVAILABLE", fmt.Sprintf("No Chinese or English name for %s %s; preview was not created.", field, id), 1)
	}
	label := bilingual(id, zh, en)
	cache[key] = label
	return label, nil
}
func nameValue(value any) string {
	valueString, _ := value.(string)
	return strings.TrimSpace(valueString)
}
func bilingual(id, zh, en string) string {
	if zh == "" {
		zh = "—"
	}
	if en == "" {
		en = "—"
	}
	return fmt.Sprintf("中文：%s；English：%s；ID：%s", zh, en, id)
}
