package mastapi

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type catalogTransport func(*http.Request) (*http.Response, error)

func (f catalogTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCatalogPollRetriesAndKeepsRequest(t *testing.T) {
	replies := []struct {
		code int
		body string
	}{{503, "busy"}, {200, `{"status":"EXECUTING"}`}, {200, `{"status":"COMPLETE","data":[{"target_name":"test"}]}`}}
	calls := 0
	var first string
	client := &http.Client{Transport: catalogTransport(func(r *http.Request) (*http.Response, error) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		if calls == 0 {
			first = string(raw)
		} else if string(raw) != first {
			t.Fatal("poll changed request")
		}
		if calls >= len(replies) {
			t.Fatal("unexpected request")
		}
		reply := replies[calls]
		calls++
		return &http.Response{StatusCode: reply.code, Body: io.NopCloser(strings.NewReader(reply.body)), Header: make(http.Header)}, nil
	})}
	rows, err := pollCatalog(client, Request{Page: 18, PageSize: 300, CacheBreaker: "same"}, false, func(time.Duration) {})
	if err != nil || len(rows) != 1 || calls != 3 {
		t.Fatalf("rows=%v calls=%d error=%v", rows, calls, err)
	}
}

func TestCatalogPollRejectsErrorStatus(t *testing.T) {
	client := &http.Client{Transport: catalogTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"status":"ERROR","msg":"failed"}`)), Header: make(http.Header)}, nil
	})}
	if _, err := pollCatalog(client, Request{Page: 18}, false, func(time.Duration) {}); err == nil {
		t.Fatal("error status accepted")
	}
}

func TestCatalogPollRetryLimit(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: catalogTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 504, Body: io.NopCloser(strings.NewReader("timeout")), Header: make(http.Header)}, nil
	})}
	if _, err := pollCatalog(client, Request{Page: 18}, false, func(time.Duration) {}); err == nil || calls != 6 {
		t.Fatalf("calls=%d error=%v", calls, err)
	}
}
