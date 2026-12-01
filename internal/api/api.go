// Package api serves the engine over HTTP (SPEC §10) and hosts the report
// canvas.
package api

import (
	"encoding/json"
	"errors"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"tabula/internal/conformance"
	"tabula/internal/eval"
	"tabula/internal/model"
	"tabula/internal/notimpl"
)

// maxBodyBytes limits request bodies.
const maxBodyBytes = 1 << 20

// Server handles API requests for one engine.
type Server struct {
	engine *eval.Engine
	web    string
	logger *log.Logger
}

// New returns a server. webDir is the directory holding the canvas files;
// an empty string disables static file serving.
func New(e *eval.Engine, webDir string, logger *log.Logger) *Server {
	return &Server{engine: e, web: webDir, logger: logger}
}

// Handler returns the HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/model", s.handleModel)
	mux.HandleFunc("/api/query", s.handleQuery)
	mux.HandleFunc("/api/reports", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", notimpl.New("T-812", "saved reports").Error())
	})
	if s.web != "" {
		mux.Handle("/", http.FileServer(http.Dir(s.web)))
	}
	return localOnly(mux)
}

// localOnly rejects requests that did not come from a page served by this
// server on a loopback host. Checking Host defeats DNS rebinding, checking
// Origin blocks cross-site requests, and requiring a JSON content type on
// API writes stops plain HTML form posts.
func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopbackHost(r.Host) {
			writeError(w, http.StatusForbidden, "FORBIDDEN_HOST", "host not allowed")
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || u.Host != r.Host {
				writeError(w, http.StatusForbidden, "FORBIDDEN_ORIGIN", "origin not allowed")
				return
			}
		}
		if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/") {
			mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || mt != "application/json" {
				writeError(w, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "content type must be application/json")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// isLoopbackHost reports whether a Host header names this machine.
func isLoopbackHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// ModelInfo is the response of GET /api/model.
type ModelInfo struct {
	Name          string         `json:"name"`
	Tables        []TableInfo    `json:"tables"`
	Relationships []RelationInfo `json:"relationships"`
	Measures      []MeasureInfo  `json:"measures"`
	DateTable     string         `json:"dateTable,omitempty"`
}

// TableInfo describes a table.
type TableInfo struct {
	Name    string       `json:"name"`
	Rows    int          `json:"rows"`
	Columns []ColumnInfo `json:"columns"`
}

// ColumnInfo describes a column.
type ColumnInfo struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// RelationInfo describes a relationship.
type RelationInfo struct {
	From        string `json:"from"`
	To          string `json:"to"`
	Active      bool   `json:"active"`
	CrossFilter string `json:"crossFilter"`
}

// MeasureInfo describes a measure.
type MeasureInfo struct {
	Table      string `json:"table"`
	Name       string `json:"name"`
	Expression string `json:"expression"`
}

func (s *Server) handleModel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "METHOD", "use GET")
		return
	}
	m := s.engine.Model()
	info := ModelInfo{Name: m.Name, DateTable: m.DateTable}
	for _, t := range m.Tables() {
		ti := TableInfo{Name: t.Name, Rows: t.Rows()}
		for _, n := range t.ColumnNames() {
			c, _ := t.Column(n)
			ti.Columns = append(ti.Columns, ColumnInfo{Name: n, Type: c.Type().String()})
		}
		info.Tables = append(info.Tables, ti)
	}
	for _, rel := range m.Relationships {
		info.Relationships = append(info.Relationships, RelationInfo{From: rel.From.String(), To: rel.To.String(), Active: rel.Active, CrossFilter: rel.CrossFilter.String()})
	}
	for _, ms := range m.Measures {
		info.Measures = append(info.Measures, MeasureInfo(ms))
	}
	writeJSON(w, http.StatusOK, info)
}

// QueryRequest is the body of POST /api/query.
type QueryRequest struct {
	Evaluate string               `json:"evaluate"`
	GroupBy  []string             `json:"groupBy,omitempty"`
	Filters  []conformance.Filter `json:"filters,omitempty"`
}

// QueryResponse is the success response of POST /api/query.
type QueryResponse struct {
	Columns   []string `json:"columns"`
	Rows      [][]any  `json:"rows"`
	ElapsedMs float64  `json:"elapsedMs"`
}

func (s *Server) handleQuery(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "METHOD", "use POST")
		return
	}
	var req QueryRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid request body: "+err.Error())
		return
	}
	if req.Evaluate == "" {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "evaluate is required")
		return
	}
	q := eval.Query{Evaluate: req.Evaluate}
	for _, g := range req.GroupBy {
		ref, err := model.ParseColumnRef(g)
		if err != nil {
			writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
			return
		}
		q.GroupBy = append(q.GroupBy, ref)
	}
	for _, f := range req.Filters {
		ref, err := model.ParseColumnRef(f.Column)
		if err != nil {
			writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
			return
		}
		flt := eval.Filter{Column: ref}
		for _, v := range f.Values {
			cv, err := conformance.FromJSON(v)
			if err != nil {
				writeError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
				return
			}
			flt.Values = append(flt.Values, cv)
		}
		q.Filters = append(q.Filters, flt)
	}
	start := time.Now()
	res, err := s.engine.Run(q)
	elapsed := float64(time.Since(start).Microseconds()) / 1000
	if err != nil {
		var ee *eval.Error
		switch {
		case notimpl.Is(err):
			writeError(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", err.Error())
		case errors.As(err, &ee):
			writeError(w, http.StatusUnprocessableEntity, ee.Code, ee.Msg)
		default:
			s.logger.Printf("query failed: %v", err)
			writeError(w, http.StatusUnprocessableEntity, "QUERY", err.Error())
		}
		return
	}
	out := QueryResponse{Columns: append(append([]string{}, req.GroupBy...), "value"), Rows: [][]any{}, ElapsedMs: elapsed}
	for _, row := range res.Rows {
		cells := make([]any, 0, len(row.Keys)+1)
		for _, k := range row.Keys {
			cells = append(cells, conformance.ToJSON(k))
		}
		cells = append(cells, conformance.ToJSON(row.Value))
		out.Rows = append(out.Rows, cells)
	}
	writeJSON(w, http.StatusOK, out)
}

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	var b errorBody
	b.Error.Code, b.Error.Message = code, msg
	writeJSON(w, status, b)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
