// Package problem is the one shape every refusal of the API takes: an RFC 9457
// problem with a dotted code. It imports nothing of the platform, so the
// packages that raise a problem (api, authn, authz) and the one that renders it
// can all depend on it without a cycle.
package problem

import (
	"encoding/json"
	"net/http"
)

// Problem is an error the API answers with as it stands, as application/problem+json.
// Its Title is the sentence a person reads: the app shows it as the API sends it,
// so it says what happened and what to do, and holds no value the person did not
// write. Detail is for the rare cause a title cannot carry, and a 500 never has one.
//
// The answers of the token service are also the errors RFC 6749 section 5.2 writes, so that an OAuth client reads
// them as it would any: OAuthError and ErrorDescription are its two members, error and error_description. A problem
// may also carry headers a client reads, such as Retry-After or WWW-Authenticate; they are no part of the body, and
// Write and Huma's error path both send them.
type Problem struct {
	Type             string `json:"type" doc:"A URI reference naming the kind of problem: always about:blank, the code says the rest."`
	Title            string `json:"title" doc:"The sentence a person reads."`
	Status           int    `json:"status" doc:"The HTTP status code."`
	Code             string `json:"code" doc:"A dotted code a program can match on, such as upload.too-large."`
	Detail           string `json:"detail,omitempty" doc:"What is specific to this occurrence, when a title cannot say it."`
	OAuthError       string `json:"error,omitempty" doc:"The error code RFC 6749 section 5.2 names, such as invalid_request, on the answers of the token service: the code says which problem it is."`
	ErrorDescription string `json:"error_description,omitempty" doc:"RFC 6749's human-readable text, the title's again, on the same answers."`

	header http.Header
}

// New is a problem with the type RFC 9457 gives one that needs no more.
func New(status int, code, title string) *Problem {
	return &Problem{Type: "about:blank", Title: title, Status: status, Code: code}
}

// WithHeader makes the problem send a header with its answer, and returns it.
func (p *Problem) WithHeader(name, value string) *Problem {
	if p.header == nil {
		p.header = http.Header{}
	}
	p.header.Set(name, value)
	return p
}

// GetHeaders is how Huma learns the headers of an error a handler returned, as its HeadersError asks. It is never nil,
// since huma.ErrorWithHeaders adds the headers it is given to this map: the problem is one request's, so it is its own.
func (p *Problem) GetHeaders() http.Header {
	if p.header == nil {
		p.header = http.Header{}
	}
	return p.header
}

// Internal is the answer to any failure the platform will not describe: no
// cause, since a cause can hold a host, a query or a credential. The cause is
// logged, under the id this names.
func Internal(requestID string) *Problem {
	title := "Something went wrong on the platform's side."
	if requestID != "" {
		title = "Something went wrong on the platform's side; its log holds request " + requestID + "."
	}
	return New(http.StatusInternalServerError, "internal", title)
}

// Error satisfies error, which is how a handler returns a problem.
func (p *Problem) Error() string { return p.Code + ": " + p.Title }

// GetStatus is how Huma learns the status of an error a handler returned.
func (p *Problem) GetStatus() int { return p.Status }

// ContentType is Huma's hook for the media type of an error body.
func (p *Problem) ContentType(contentType string) string {
	if contentType == "application/json" {
		return "application/problem+json"
	}
	return contentType
}

// MarshalJSON writes the type even for a Problem built as a literal, so no
// body leaves without the member the document promises.
func (p Problem) MarshalJSON() ([]byte, error) {
	type plain Problem
	if p.Type == "" {
		p.Type = "about:blank"
	}
	return json.Marshal(plain(p))
}

// Write answers a request with the problem, for the places no Huma operation
// is in charge of the response: the middleware, the registry's checks.
func Write(w http.ResponseWriter, p *Problem) {
	for name, values := range p.header {
		w.Header()[name] = values
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(p.Status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(p)
}
