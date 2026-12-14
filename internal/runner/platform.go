package runner

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	// requestTimeout is how long one request may take, its answer read to the end: a stalled platform or CI is an
	// attempt that failed, and the next is made.
	requestTimeout = 30 * time.Second
	// uploadTimeout is how long the upload may take: the time the platform itself allows a result's body to arrive
	// (ingest's bodyReadTimeout), so that a request the platform would take is not cut by the client, on a slow link
	// with a result near the cap. The command's own timeout still bounds the whole.
	uploadTimeout = 2 * time.Minute

	// attempts is how many times a request that failed in a way another attempt may mend is made, the first included.
	attempts = 3
	// maxWait is the longest the command waits between two attempts, whatever a server asks.
	maxWait = time.Minute
	// maxAnswer is the most of an answer that is read: every answer the platform and a CI give is a small object.
	maxAnswer = 1 << 20
	// maxTitle is the most of a refusal's title that is printed, in characters: a title is a sentence, and what
	// is printed of one a platform of unknown hands wrote is bounded, since a line shown inert can grow eightfold.
	maxTitle = 300

	problemType = "application/problem+json"
)

// defaultWaits are the waits between the first attempt and the second, and the second and the third, when the server
// names none.
var defaultWaits = [attempts - 1]time.Duration{5 * time.Second, 10 * time.Second}

// session is one run of the command against one platform: the client that holds the command's limits, and where and
// for what the requests go.
type session struct {
	deps    Deps
	origin  string
	project string
	timeout time.Duration
}

// client is the client a request is sent with: the caller's, or a plain one, with the request held to limit, and no
// redirect followed. A redirect is an answer the command does not take, so a token is never sent to an address the
// platform or the CI named in passing.
func (d Deps) client(limit time.Duration) *http.Client {
	var own http.Client
	if d.Client != nil {
		own = *d.Client
	}
	own.Timeout = limit
	own.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &own
}

// failure is how an attempt ended when it gave no answer: what the command says if it is the last, whether another
// attempt may mend it, and how long the server asked to wait, as it wrote it.
type failure struct {
	stop       *stop
	retryable  bool
	retryAfter string
}

// retrying makes an attempt until it gives its answer, fails in a way another attempt cannot mend, has been made
// three times, or the command's time is up. Between two attempts it waits what the server asked, up to a minute, and
// else 5 seconds and then 10.
func retrying[T any](ctx context.Context, s *session, attempt func() (T, *failure)) (T, *stop) {
	var none T
	for n := 1; ; n++ {
		answer, failed := attempt()
		if failed == nil {
			return answer, nil
		}
		if ctx.Err() != nil {
			return none, s.over(ctx)
		}
		if !failed.retryable || n == attempts {
			return none, failed.stop
		}
		if err := s.deps.sleep(ctx, s.waitAfter(n, failed.retryAfter)); err != nil {
			return none, s.over(ctx)
		}
	}
}

// over is the stop of a command whose time ran out, or that was told to stop.
func (s *session) over(ctx context.Context) *stop {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return couldNot("the command took longer than " + DurationWords(s.timeout))
	}
	return couldNot("interrupted")
}

// waitAfter is how long to wait after the nth attempt failed: what the server's Retry-After says, in seconds or as a
// date, up to a minute, and else the default of that attempt.
func (s *session) waitAfter(n int, retryAfter string) time.Duration {
	retryAfter = strings.TrimSpace(retryAfter)
	if seconds, err := strconv.ParseInt(retryAfter, 10, 32); err == nil && seconds >= 0 {
		return min(time.Duration(seconds)*time.Second, maxWait)
	}
	if date, err := http.ParseTime(retryAfter); err == nil {
		return min(max(date.Sub(s.deps.clock()), 0), maxWait)
	}
	return defaultWaits[n-1]
}

// newRequest is a request of the headers every one of the command's carries: JSON accepted, the command named, and,
// for a POST, the header the platform asks of a request that changes something.
func (s *session) newRequest(ctx context.Context, method, address string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "quorum-runner/"+s.deps.version())
	if method == http.MethodPost {
		req.Header.Set("X-Quorum-Platform", "1")
	}
	return req, nil
}

// answer is what a request was answered with, read to the end.
type answer struct {
	status int
	header http.Header
	body   []byte
}

// do sends a request, held to limit, and reads its answer to the end, up to maxAnswer bytes. An answer that does not
// arrive whole is an error, whatever its status said.
func (s *session) do(req *http.Request, limit time.Duration) (answer, error) {
	resp, err := s.deps.client(limit).Do(req)
	if err != nil {
		return answer{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return answer{}, err
	}
	return answer{status: resp.StatusCode, header: resp.Header, body: body}, nil
}

// retryableStatus says whether another attempt may find the server better: it is busy, it failed, or it did not get
// the request in time, which its own words say to try again.
func retryableStatus(status int) bool {
	return status == http.StatusRequestTimeout || status == http.StatusTooManyRequests || status >= http.StatusInternalServerError
}

// usable says whether a word is one a header can carry as a token: printable ASCII with no space.
func usable(token string) bool {
	if token == "" {
		return false
	}
	return !strings.ContainsFunc(token, func(r rune) bool { return r <= ' ' || r >= 0x7f })
}

// The failures that are the platform's, in Decision 12's words.
func (s *session) unanswered() *failure {
	return &failure{stop: couldNot("the platform did not answer at " + s.origin), retryable: true}
}

func unreadable() *failure {
	return &failure{stop: couldNot("the platform's answer could not be read")}
}

// refusedBy is what a platform answer that is no success comes to: a server that is busy or failed is retried and, in
// the end, answered N; a problem the platform gave for a request it will not take is a refusal, and its title is the
// platform's words; and any other answer, which no platform of this runner's gives, is answered N.
func refusedBy(a answer) *failure {
	answered := couldNot("the platform answered " + strconv.Itoa(a.status))
	if retryableStatus(a.status) {
		return &failure{stop: answered, retryable: true, retryAfter: a.header.Get("Retry-After")}
	}
	if a.status >= http.StatusBadRequest && a.status < http.StatusInternalServerError {
		if title, found := problemTitle(a); found {
			return &failure{stop: refused(title)}
		}
	}
	return &failure{stop: answered}
}

// problemTitle is the title of an RFC 9457 problem the platform answered with, the sentence a person reads, cut to
// maxTitle characters with a closing ellipsis when it is longer.
func problemTitle(a answer) (string, bool) {
	media, _, err := mime.ParseMediaType(a.header.Get("Content-Type"))
	if err != nil || media != problemType {
		return "", false
	}
	var problem struct {
		Title string `json:"title"`
	}
	if json.Unmarshal(a.body, &problem) != nil || strings.TrimSpace(problem.Title) == "" {
		return "", false
	}
	if letters := []rune(problem.Title); len(letters) > maxTitle {
		return string(letters[:maxTitle-1]) + "…", true
	}
	return problem.Title, true
}

// exchange trades a CI token for a token that submits to the project, as RFC 8693 writes it: a form of five
// parameters, the CI token among them, and never in an address or a header. The answer's access_token is the submit
// token, a bearer.
func (s *session) exchange(ctx context.Context, ciToken string) (string, *failure) {
	form := url.Values{
		"grant_type":         {"urn:ietf:params:oauth:grant-type:token-exchange"},
		"subject_token":      {ciToken},
		"subject_token_type": {"urn:ietf:params:oauth:token-type:id_token"},
		"audience":           {s.origin},
		"resource":           {s.origin + "/v1/projects/" + s.project},
	}
	req, err := s.newRequest(ctx, http.MethodPost, s.origin+"/v1/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", s.unanswered()
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	got, err := s.do(req, requestTimeout)
	if err != nil {
		return "", s.unanswered()
	}
	if got.status != http.StatusOK {
		return "", refusedBy(got)
	}
	return bearerOf(got)
}

// bearerOf is the submit token a 200 of the token service gives, RFC 6749 section 5.1's access_token of the type Bearer, for
// the exchange and for the device grant alike.
func bearerOf(a answer) (string, *failure) {
	var given struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
	}
	if json.Unmarshal(a.body, &given) != nil || !usable(given.AccessToken) || !strings.EqualFold(given.TokenType, "Bearer") {
		return "", unreadable()
	}
	return given.AccessToken, nil
}

// report is what a submission came to: the lines that say it, and the number of the run.
type report struct {
	lines  []string
	number int
}

// upload sends the result file, streamed from disk with its length, to the project, as the submit token's bearer.
// The file is opened for each attempt, so that an attempt that was cut short does not leave the next one with the end
// of it. 201, 200 and 202 are the run read, the bytes that were a run already and the run stored unread.
func (s *session) upload(ctx context.Context, submitToken, path string) (report, *failure) {
	unread := &failure{stop: cannotRead(path)}
	file, err := os.Open(path)
	if err != nil {
		return report{}, unread
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return report{}, unread
	}

	// The file itself is the body, so that the result is never held in memory whole, and the platform's cap is read off
	// its length. A file of no bytes is no body at all: a body of length zero is otherwise sent as one of no known
	// length, which the cap could not be read off.
	var body io.Reader = http.NoBody
	if info.Size() > 0 {
		body = file
	}
	req, err := s.newRequest(ctx, http.MethodPost, s.origin+"/v1/projects/"+s.project+"/runs", body)
	if err != nil {
		return report{}, s.unanswered()
	}
	if info.Size() > 0 {
		req.ContentLength = info.Size()
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+submitToken)
	got, err := s.do(req, uploadTimeout)
	if err != nil {
		return report{}, s.unanswered()
	}
	switch got.status {
	case http.StatusOK, http.StatusCreated, http.StatusAccepted:
	default:
		return report{}, refusedBy(got)
	}
	var outcome Outcome
	if json.Unmarshal(got.body, &outcome) != nil {
		return report{}, unreadable()
	}
	lines, ok := runLines(outcome, s.project, runAddress(s.origin, s.project, outcome.Run.Number))
	if !ok {
		return report{}, unreadable()
	}
	return report{lines: lines, number: outcome.Run.Number}, nil
}
