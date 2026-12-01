package api

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"tabula/internal/eval"
	"tabula/internal/load"
)

func server(t *testing.T) *httptest.Server {
	t.Helper()
	m, err := load.LoadModel(filepath.Join("..", "..", "tests", "conformance", "mini", "model.json"))
	if err != nil {
		t.Fatal(err)
	}
	s := New(eval.New(m), "", log.New(io.Discard, "", 0))
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts
}

func post(t *testing.T, ts *httptest.Server, body string) (int, map[string]any) {
	t.Helper()
	resp, err := http.Post(ts.URL+"/api/query", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, out
}

func TestModelEndpoint(t *testing.T) {
	ts := server(t)
	resp, err := http.Get(ts.URL + "/api/model")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var info ModelInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		t.Fatal(err)
	}
	if len(info.Tables) != 4 || info.DateTable != "Date" || len(info.Measures) != 5 {
		t.Fatalf("unexpected model info: %+v", info)
	}
}

func TestQueryGroupBy(t *testing.T) {
	ts := server(t)
	code, out := post(t, ts, `{"evaluate":"SUM(Sales[Amount])","groupBy":["Sales[StoreKey]"]}`)
	if code != http.StatusOK {
		t.Fatalf("status %d: %v", code, out)
	}
	rows := out["rows"].([]any)
	if len(rows) != 2 {
		t.Fatalf("rows = %v", rows)
	}
	first := rows[0].([]any)
	if first[0].(float64) != 1 || first[1].(float64) != 94 {
		t.Fatalf("first row = %v", first)
	}
}

func TestQueryErrors(t *testing.T) {
	ts := server(t)
	cases := []struct {
		body string
		code int
		err  string
	}{
		{`{"evaluate":"SUM(Sales[Amount]) / 0"}`, http.StatusUnprocessableEntity, "DIV0"},
		{`{"evaluate":"SUM(Sales[Amount]"}`, http.StatusUnprocessableEntity, "SYNTAX"},
		{`{"evaluate":"CALC([Total], ALL(Store))"}`, http.StatusNotImplemented, "NOT_IMPLEMENTED"},
		{`{"evaluate":""}`, http.StatusBadRequest, "BAD_REQUEST"},
		{`{"evaluate":"1","bogus":true}`, http.StatusBadRequest, "BAD_REQUEST"},
		{`{"evaluate":"1","groupBy":["nope"]}`, http.StatusBadRequest, "BAD_REQUEST"},
	}
	for _, c := range cases {
		code, out := post(t, ts, c.body)
		if code != c.code {
			t.Errorf("%s: status %d, want %d", c.body, code, c.code)
			continue
		}
		e := out["error"].(map[string]any)
		if e["code"] != c.err {
			t.Errorf("%s: code %v, want %s", c.body, e["code"], c.err)
		}
	}
}

func TestMethodChecks(t *testing.T) {
	ts := server(t)
	resp, err := http.Get(ts.URL + "/api/query")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET /api/query: %d", resp.StatusCode)
	}
}

func TestLocalOnlyGuard(t *testing.T) {
	ts := server(t)
	cases := []struct {
		name   string
		method string
		host   string
		origin string
		ctype  string
		want   int
	}{
		{"rebound host", http.MethodGet, "evil.example:8080", "", "", http.StatusForbidden},
		{"foreign origin", http.MethodPost, "", "http://evil.example", "application/json", http.StatusForbidden},
		{"form post", http.MethodPost, "", "", "text/plain", http.StatusUnsupportedMediaType},
		{"localhost name", http.MethodGet, "localhost:1", "", "", http.StatusOK},
	}
	for _, c := range cases {
		path := "/api/model"
		if c.method == http.MethodPost {
			path = "/api/query"
		}
		req, err := http.NewRequest(c.method, ts.URL+path, strings.NewReader(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		if c.host != "" {
			req.Host = c.host
		}
		if c.origin != "" {
			req.Header.Set("Origin", c.origin)
		}
		if c.ctype != "" {
			req.Header.Set("Content-Type", c.ctype)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != c.want {
			t.Errorf("%s: got %d, want %d", c.name, resp.StatusCode, c.want)
		}
	}
}
