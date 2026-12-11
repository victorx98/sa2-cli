package main

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/victorx98/sa2-cli/internal/app"
)

var example = regexp.MustCompile("(?m)(^[ \\t]*|`)sa2[ \\t]+([^`\\r\\n]+)")

type guideExamples struct {
	registry  app.Registry
	notesFile string
}

func (g guideExamples) check(text string) error {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\\\n", "")
	for _, m := range example.FindAllStringSubmatch(text, -1) {
		words, err := shellWords(m[2])
		if err == nil {
			err = g.validate(words, m[1] == "`")
		}
		if err != nil {
			return fmt.Errorf("invalid example %q: %w", "sa2 "+m[2], err)
		}
	}
	return nil
}

// Read shell quoting without invoking a shell or expanding the user's environment.
func shellWords(line string) ([]string, error) {
	var words []string
	var word strings.Builder
	var quote rune
	var started, escaped bool
	for _, ch := range line {
		switch {
		case escaped:
			if quote == '"' && !strings.ContainsRune("\\\"$`", ch) {
				word.WriteRune('\\')
			}
			word.WriteRune(ch)
			escaped = false
		case ch == '\\' && quote != '\'':
			escaped, started = true, true
		case quote != 0:
			if ch == quote {
				quote = 0
			} else {
				word.WriteRune(ch)
			}
		case ch == '\'' || ch == '"':
			quote, started = ch, true
		case unicode.IsSpace(ch):
			if started {
				words = append(words, word.String())
				word.Reset()
				started = false
			}
		default:
			word.WriteRune(ch)
			started = true
		}
	}
	if quote != 0 || escaped {
		return nil, fmt.Errorf("unclosed quote or escape")
	}
	if started {
		words = append(words, word.String())
	}
	return words, nil
}

// Inline spans can name a command or group. Shell examples and spans with
// options must pass the real parser, including required flags and value checks.
func (g guideExamples) validate(words []string, inline bool) error {
	argv := make([]string, len(words))
	var option string
	inOptional := false
	for i, word := range words {
		if strings.HasPrefix(word, "[--") {
			inOptional = true
			word = strings.TrimPrefix(word, "[")
		}
		if inOptional && strings.HasSuffix(word, "]") {
			word = strings.TrimSuffix(word, "]")
			inOptional = false
		}
		if strings.HasPrefix(word, "-") {
			name, value, assigned := strings.Cut(word, "=")
			option = strings.TrimLeft(name, "-")
			if assigned {
				word = name + "=" + g.sample(option, value)
				option = ""
			}
		} else {
			word = g.sample(option, word)
			option = ""
		}
		argv[i] = word
	}
	if inOptional {
		return fmt.Errorf("unclosed optional arguments")
	}
	return g.validateChoices(argv, inline, 0)
}

func (g guideExamples) validateChoices(argv []string, inline bool, start int) error {
	for i := start; i < len(argv); i++ {
		// These are the choice expressions used in the maintained guides.
		value := argv[i]
		if value != "student|mentor" && value != "shared|mentor-only" {
			continue
		}
		for _, choice := range strings.Split(value, "|") {
			argv[i] = choice
			err := g.validateChoices(argv, inline, i+1)
			argv[i] = value
			if err != nil {
				return err
			}
		}
		return nil
	}
	if inline && g.registry.HasPath(argv) {
		return nil
	}
	return g.registry.Validate(argv)
}

func (g guideExamples) sample(option, word string) string {
	const id = "11111111-1111-4111-8111-111111111111"
	if option == "notes-file" && word != "" {
		return g.notesFile
	}
	switch word {
	case "<命令>":
		return "whoami"
	case "RESOURCE":
		return "companies"
	case "ACTION":
		return "mock-list"
	case "$SA2_ACCOUNT_EMAIL":
		return "243099926@qq.com"
	case "ORIGIN":
		return "https://fixture.invalid"
	case "ID", "S", "M", "STUDENT_ID", "REPORT_ID", "INTERVIEW_ID", "LINK_ID", "JOB_ID",
		"$STUDENT_ID", "$CONTRACT_ID", "$PRODUCT_ID", "$SOP_TEMPLATE_ID", "$USER_ID":
		return id
	case "UPDATED_AT":
		return "2026-06-01T09:00:00.000Z"
	case "FUTURE_START":
		return fmt.Sprintf("%04d-01-15T09:00:00+08:00", time.Now().UTC().Year()+1)
	case "…":
		switch option {
		case "id":
			return id
		case "from":
			return "2026-01-05"
		case "to":
			return "2026-01-06"
		case "timezone":
			return "Asia/Shanghai"
		case "duration":
			return "30"
		case "entitlement":
			return "Internal"
		case "start":
			return g.sample(option, "FUTURE_START")
		}
		if strings.HasSuffix(option, "-id") {
			return id
		}
		return "example"
	}
	return word
}
