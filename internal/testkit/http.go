// Package testkit provides isolated HTTP fixtures for CLI tests.
package testkit

import "net/http"

type Transport func(*http.Request) (*http.Response, error)

func (f Transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
