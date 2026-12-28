package collector

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestJSONWriterHandler(t *testing.T) {
	const body = `[
	  {"age": 5, "type": "network-error", "url": "https://example.com/?a=1&b=2", "body": {
	    "sampling_fraction": 0.5, "elapsed_time": 12, "phase": "application", "type": "http.error",
	    "server_ip": "192.0.2.1", "protocol": "h2", "referrer": "https://example.com/\nx", "method": "GET",
	    "request_headers": {"If-None-Match": ["abc"]}, "response_headers": {}, "status_code": 404, "extra": true}},
	  {"age": 0, "type": "network-error", "url": "https://example.com/2", "body": {"type": "dns.unreachable"}}
	]`
	var out bytes.Buffer
	h := NewNELHandler(NewJSONWriter(&out))
	h.NumberOfProxies = 1
	h.AllowAdditionalBody = true

	req := httptest.NewRequest("POST", "/", strings.NewReader(body))
	req.Header.Set("X-Forwarded-For", "198.51.100.7")
	resp := httptest.NewRecorder()
	h.ServeHTTP(resp, req)
	if resp.Code != 200 {
		t.Fatalf("status = %d, want 200", resp.Code)
	}

	if !strings.Contains(out.String(), "a=1&b=2") {
		t.Errorf("'&' was escaped: %s", out.String())
	}
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d lines, want 2: %q", len(lines), out.String())
	}
	var got []map[string]any
	for _, l := range lines {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("bad line %q: %v", l, err)
		}
		for _, k := range []string{"timestamp", "hostname"} { // These vary.
			if s, _ := m[k].(string); s == "" {
				t.Errorf("%s is missing from %q", k, l)
			}
			delete(m, k)
		}
		got = append(got, m)
	}
	want := []map[string]any{
		{
			"age": 5.0, "type": "network-error", "url": "https://example.com/?a=1&b=2", "client_ip": "198.51.100.7",
			"sampling_fraction": 0.5, "elapsed_time": 12.0, "phase": "application", "body_type": "http.error",
			"server_ip": "192.0.2.1", "protocol": "h2", "referrer": "https://example.com/\nx", "method": "GET",
			"request_headers": map[string]any{"If-None-Match": []any{"abc"}},
			"status_code":     404.0, "additional_body": map[string]any{"extra": true},
		},
		{
			"age": 0.0, "type": "network-error", "url": "https://example.com/2", "client_ip": "198.51.100.7",
			"sampling_fraction": 0.0, "elapsed_time": 0.0, "phase": "", "body_type": "dns.unreachable",
			"server_ip": "", "protocol": "", "referrer": "", "method": "", "status_code": 0.0,
		},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("wrong output (-want +got):\n%s", diff)
	}
}

func TestJSONWriterConcurrent(t *testing.T) {
	var out bytes.Buffer
	w := NewJSONWriter(&out)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := w.Write(context.Background(), []NelRecord{{URL: "a"}, {URL: "b"}}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if got := strings.Count(out.String(), "\n"); got != 40 {
		t.Errorf("got %d lines, want 40", got)
	}
}

type badWriter struct{}

func (badWriter) Write([]byte) (int, error) { return 0, errors.New("broken") }

func TestJSONWriterError(t *testing.T) {
	if err := NewJSONWriter(badWriter{}).Write(context.Background(), []NelRecord{{}}); err == nil {
		t.Error("got no error from a failed write")
	}
}
