// Package api talks to the Pantech Dynamics public API
// (https://docs.pantechdynamics.com/api): API-key auth, an Idempotency-Key
// on every write, retries the way the API's conventions ask, and errors as
// problem documents with a stable code.
package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// DefaultBaseURL is the production API. Paths are relative to /public/v1.
const DefaultBaseURL = "https://api.pantechdynamics.com"

const prefix = "/public/v1"

type Client struct {
	BaseURL   string // e.g. https://api.pantechdynamics.com, no trailing slash
	Key       string // PAN_…
	UserAgent string
	HTTP      *http.Client
	// Retries is how many times a request is retried after a network error,
	// a 429, a 500 or a 503, with the same Idempotency-Key. Default 3.
	Retries int
}

func New(baseURL, key, userAgent string) *Client {
	return &Client{
		BaseURL:   strings.TrimRight(baseURL, "/"),
		Key:       key,
		UserAgent: userAgent,
		HTTP:      &http.Client{Timeout: 60 * time.Second},
		Retries:   3,
	}
}

type Problem struct {
	Status    int    `json:"status"`
	Code      string `json:"code"`
	Title     string `json:"title"`
	Detail    string `json:"detail"`
	RequestID string `json:"request_id"`
	// RetryAfter is the wait a 429 asked for (Retry-After), or 0.
	RetryAfter time.Duration `json:"-"`
	Errors     []struct {
		Field   string `json:"field"`
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"errors"`
}

func (p *Problem) Error() string {
	msg := p.Detail
	if msg == "" || (len(p.Errors) > 0 && msg == p.fieldErrorsDetail()) {
		// A 422's detail is built from its field errors ("field: message;
		// …"), which are listed one per line below: lead with the title.
		msg = p.Title
	}
	if msg == "" {
		msg = http.StatusText(p.Status)
	}
	var b strings.Builder
	b.WriteString(msg)
	for _, e := range p.Errors {
		text := e.Message
		if text == "" {
			text = e.Code
		}
		if e.Field == "" {
			fmt.Fprintf(&b, "\n  %s", text)
		} else {
			fmt.Fprintf(&b, "\n  %s: %s", e.Field, text)
		}
	}
	switch {
	case p.Code != "" && p.RequestID != "":
		fmt.Fprintf(&b, "\n(%s, request %s)", p.Code, p.RequestID)
	case p.Code != "":
		fmt.Fprintf(&b, "\n(%s)", p.Code)
	case p.RequestID != "":
		fmt.Fprintf(&b, "\n(request %s)", p.RequestID)
	}
	return b.String()
}

// AsFlags names a problem's field errors the way the command spelled them:
// the API's request field ("ssh_key_id") becomes the flag ("--ssh-key").
// Fields with no flag in names are left as the API sent them. Any other
// error is returned unchanged.
func AsFlags(err error, names map[string]string) error {
	var p *Problem
	if !errors.As(err, &p) {
		return err
	}
	if len(p.Errors) > 0 && p.Detail == p.fieldErrorsDetail() {
		// The detail repeats the field errors under their API names; the
		// renamed list below says the same, so lead with the title.
		p.Detail = ""
	}
	for i, e := range p.Errors {
		if flag, ok := names[e.Field]; ok {
			p.Errors[i].Field = flag
		}
	}
	return err
}

// fieldErrorsDetail is the detail the API builds from the field errors
// alone: "field: message; field2: message2." (each message without its
// final full stop).
func (p *Problem) fieldErrorsDetail() string {
	parts := make([]string, 0, len(p.Errors))
	for _, e := range p.Errors {
		m := strings.TrimSuffix(strings.TrimSpace(e.Message), ".")
		if e.Field != "" {
			m = e.Field + ": " + m
		}
		parts = append(parts, m)
	}
	return strings.Join(parts, "; ") + "."
}

func IsCode(err error, code string) bool {
	var p *Problem
	return errors.As(err, &p) && p.Code == code
}

// HasFieldCode reports whether err is, or wraps, a problem naming field
// with this field error code.
func HasFieldCode(err error, field, code string) bool {
	var p *Problem
	if !errors.As(err, &p) {
		return false
	}
	for _, fe := range p.Errors {
		if fe.Field == field && fe.Code == code {
			return true
		}
	}
	return false
}

// Request is one call. Path is relative to /public/v1, e.g. "/instances".
type Request struct {
	Method string
	Path   string
	Query  url.Values
	Body   any // marshalled as JSON when not nil; a json.RawMessage is sent as is
	// RawBody sends bytes as-is instead of JSON-encoding Body (for binary
	// uploads). ContentType sets the Content-Type header (default
	// application/octet-stream).
	RawBody     []byte
	ContentType string
	// NoRetry sends the request once. For writes the API does not replay
	// by Idempotency-Key (creating or deleting an SSH key): a retry after a
	// lost answer would act twice, or lose a generated private key.
	NoRetry bool
	// NoIdempotencyKey sends a write without an Idempotency-Key, for the
	// few routes that make nothing and take none (drafting a goal).
	NoIdempotencyKey bool
	// Header adds headers to the request, such as If-Match, or an Accept
	// for an answer that is not JSON. Authorization, Idempotency-Key and
	// Content-Type are the client's own and cannot be replaced.
	Header http.Header
}

type Response struct {
	Status     int
	Body       []byte
	retryAfter time.Duration
}

// Do sends req and decodes a 2xx JSON body into out (if out is not nil).
// Writes carry an Idempotency-Key, reused across retries so a change cannot
// happen twice.
func (c *Client) Do(ctx context.Context, req Request, out any) (*Response, error) {
	var payload []byte
	var contentType string
	switch {
	case req.RawBody != nil:
		payload = req.RawBody
		contentType = req.ContentType
		if contentType == "" {
			contentType = "application/octet-stream"
		}
	case req.Body != nil:
		var err error
		if raw, ok := req.Body.(json.RawMessage); ok {
			payload = raw
		} else if payload, err = json.Marshal(req.Body); err != nil {
			return nil, fmt.Errorf("encoding the request: %w", err)
		}
		contentType = "application/json"
	}
	idempotencyKey := ""
	if req.Method != http.MethodGet && req.Method != http.MethodHead && !req.NoIdempotencyKey {
		idempotencyKey = newUUID()
	}

	target := c.BaseURL + prefix + req.Path
	if len(req.Query) > 0 {
		target += "?" + req.Query.Encode()
	}

	for attempt := 0; ; attempt++ {
		res, err := c.send(ctx, req.Method, target, payload, contentType, idempotencyKey, req.Header)
		wait, retry := c.retryAfter(attempt, res, err)
		if req.NoRetry {
			retry = false
		}
		if retry {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(wait):
				continue
			}
		}
		if err != nil {
			var netErr *NetworkError
			if errors.As(err, &netErr) && idempotencyKey != "" {
				// A write whose answer never came may still have been
				// applied: say so, rather than inviting a blind retry.
				netErr.Write = true
			}
			return nil, err
		}
		if res.Status >= 400 {
			return res, problemFrom(res)
		}
		if out != nil && len(res.Body) > 0 {
			if err := json.Unmarshal(res.Body, out); err != nil {
				return res, fmt.Errorf("reading the API's answer: %w", err)
			}
		}
		return res, nil
	}
}

// Download streams a binary response body to dst without buffering it in memory.
// Retries happen only before any bytes have been written to dst.
func (c *Client) Download(ctx context.Context, req Request, dst io.Writer) (int64, error) {
	method := req.Method
	if method == "" {
		method = http.MethodGet
	}
	target := c.BaseURL + prefix + req.Path
	if len(req.Query) > 0 {
		target += "?" + req.Query.Encode()
	}
	for attempt := 0; ; attempt++ {
		httpReq, err := http.NewRequestWithContext(ctx, method, target, nil)
		if err != nil {
			return 0, err
		}
		for k, v := range req.Header {
			switch http.CanonicalHeaderKey(k) {
			case "Authorization", "Idempotency-Key", "Content-Type":
				continue
			}
			httpReq.Header[http.CanonicalHeaderKey(k)] = v
		}
		httpReq.Header.Set("Authorization", "Bearer "+c.Key)
		if httpReq.Header.Get("Accept") == "" {
			httpReq.Header.Set("Accept", "*/*")
		}
		if c.UserAgent != "" {
			httpReq.Header.Set("User-Agent", c.UserAgent)
		}
		res, err := c.HTTP.Do(httpReq)
		if err != nil {
			netErr := &NetworkError{Err: err}
			wait, retry := c.retryAfter(attempt, nil, netErr)
			if req.NoRetry {
				retry = false
			}
			if retry {
				select {
				case <-ctx.Done():
					return 0, ctx.Err()
				case <-time.After(wait):
					continue
				}
			}
			return 0, netErr
		}
		if res.StatusCode >= 400 {
			data, rerr := io.ReadAll(io.LimitReader(res.Body, 32<<20))
			_ = res.Body.Close()
			if rerr != nil {
				return 0, &NetworkError{Err: rerr}
			}
			apiRes := &Response{Status: res.StatusCode, Body: data}
			if s, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && s >= 0 {
				apiRes.retryAfter = time.Duration(s) * time.Second
			}
			wait, retry := c.retryAfter(attempt, apiRes, nil)
			if req.NoRetry {
				retry = false
			}
			if retry {
				select {
				case <-ctx.Done():
					return 0, ctx.Err()
				case <-time.After(wait):
					continue
				}
			}
			return 0, problemFrom(apiRes)
		}
		n, copyErr := io.Copy(dst, res.Body)
		_ = res.Body.Close()
		if copyErr != nil {
			return n, &NetworkError{Err: copyErr}
		}
		return n, nil
	}
}

func (c *Client) send(ctx context.Context, method, target string, payload []byte, contentType, idempotencyKey string, extra http.Header) (*Response, error) {
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, err
	}
	for k, v := range extra {
		switch http.CanonicalHeaderKey(k) {
		case "Authorization", "Idempotency-Key", "Content-Type":
			continue
		}
		httpReq.Header[http.CanonicalHeaderKey(k)] = v
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.Key)
	if httpReq.Header.Get("Accept") == "" {
		httpReq.Header.Set("Accept", "application/json")
	}
	if c.UserAgent != "" {
		httpReq.Header.Set("User-Agent", c.UserAgent)
	}
	if payload != nil && contentType != "" {
		httpReq.Header.Set("Content-Type", contentType)
	}
	if idempotencyKey != "" {
		httpReq.Header.Set("Idempotency-Key", idempotencyKey)
	}
	res, err := c.HTTP.Do(httpReq)
	if err != nil {
		return nil, &NetworkError{Err: err}
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return nil, &NetworkError{Err: err}
	}
	out := &Response{Status: res.StatusCode, Body: data}
	if s, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && s >= 0 {
		out.retryAfter = time.Duration(s) * time.Second
	}
	return out, nil
}

// maxRetryAfter is the longest Retry-After the client waits out by itself.
const maxRetryAfter = 60 * time.Second

// retryAfter decides whether to try again and how long to wait: network
// errors, 429 (after Retry-After) and 500/503 (backing off 1s, 2s, 4s).
func (c *Client) retryAfter(attempt int, res *Response, err error) (time.Duration, bool) {
	if attempt >= c.Retries || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return 0, false
	}
	backoff := time.Duration(1<<attempt) * time.Second
	switch {
	case err != nil:
		return backoff, true
	case res.Status == http.StatusTooManyRequests:
		// A wait longer than maxRetryAfter (a daily bound, such as goal
		// drafts) is not slept through: the error says how long to wait.
		if res.retryAfter > maxRetryAfter {
			return 0, false
		}
		if res.retryAfter > 0 {
			return res.retryAfter, true
		}
		return backoff, true
	case res.Status == http.StatusInternalServerError || res.Status == http.StatusServiceUnavailable:
		return backoff, true
	}
	return 0, false
}

type NetworkError struct {
	Err error
	// Write is set for a change (POST, PUT, PATCH, DELETE).
	Write bool
}

func (e *NetworkError) Error() string {
	var netErr net.Error
	timedOut := errors.Is(e.Err, context.DeadlineExceeded) || (errors.As(e.Err, &netErr) && netErr.Timeout())
	switch {
	case timedOut && e.Write:
		return "the API did not answer in time. The change may still have gone through: check with the matching list or get command before trying again"
	case timedOut:
		return "the API did not answer in time. Try again in a moment"
	case e.Write:
		return "the connection to the API failed. If it dropped after the request was sent, the change may have gone through: check with the matching list or get command before trying again"
	}
	return "could not reach the API. Check your internet connection and try again"
}
func (e *NetworkError) Unwrap() error { return e.Err }

func problemFrom(res *Response) error {
	p := &Problem{Status: res.Status}
	// A problem document is kept whatever part of it came: a code, a
	// detail, a title or field errors. Anything else is shown as sent.
	if err := json.Unmarshal(res.Body, p); err != nil || (p.Code == "" && p.Detail == "" && p.Title == "" && len(p.Errors) == 0) {
		*p = Problem{}
		p.Detail = strings.TrimSpace(string(res.Body))
		// An HTML or oversized page (a proxy's error page) is never printed:
		// its status says what happened.
		if len(p.Detail) > 300 || p.Detail == "" || strings.HasPrefix(p.Detail, "<") {
			p.Detail = http.StatusText(res.Status)
			if res.Status >= 500 {
				p.Detail = fmt.Sprintf("the API is temporarily unavailable (%d %s). Try again in a moment", res.Status, http.StatusText(res.Status))
			}
		}
	}
	p.Status = res.Status
	p.RetryAfter = res.retryAfter
	return p
}

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
