// Package clierr describes failures that commands can return to a CLI caller.
package clierr

import (
	"encoding/json"
	"errors"
)

type Error struct {
	Code       string         `json:"code"`
	Message    string         `json:"message"`
	Exit       int            `json:"-"`
	RequestID  string         `json:"requestId,omitempty"`
	SessionID  string         `json:"sessionId,omitempty"`
	LastStatus string         `json:"lastStatus,omitempty"`
	HTTPStatus int            `json:"httpStatus,omitempty"`
	Blockers   []string       `json:"blockers,omitempty"`
	Details    map[string]any `json:"-"`
}

func (e *Error) Error() string { return e.Message }
func New(code, message string, exit int) *Error {
	return &Error{Code: code, Message: message, Exit: exit}
}

var Argument = New("INVALID_ARGUMENT", "Check the command and options with --help.", 2)

// Public preserves context deliberately wrapped around a public command error.
func Public(err error) (*Error, bool) {
	var e *Error
	if !errors.As(err, &e) {
		return nil, false
	}
	if err.Error() == e.Message {
		return e, true
	}
	copy := *e
	copy.Message = err.Error()
	return &copy, true
}

func (e *Error) MarshalJSON() ([]byte, error) {
	type wire Error
	if len(e.Details) == 0 {
		return json.Marshal((*wire)(e))
	}
	fields := make(map[string]any, len(e.Details)+2)
	for k, v := range e.Details {
		fields[k] = v
	}
	base, err := json.Marshal((*wire)(e))
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(base, &fields); err != nil {
		return nil, err
	}
	return json.Marshal(fields)
}
