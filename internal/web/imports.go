package web

import (
	"encoding/json"
	"errors"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/cornfeedhobo/searcharr/internal/imports"
	"github.com/cornfeedhobo/searcharr/internal/store"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

func (s *Server) importRoutes() {
	s.Imports = imports.New(s.DB, s.Now, &s.edits)
	for _, route := range []string{"GET /imports", "GET /api/imports", "GET /api/imports/count", "GET /api/imports/{id}/proposal", "POST /api/imports/{id}/import", "POST /api/imports/{id}/discard", "GET /api/imports/{id}/commands/{command_id}"} {
		s.HandleFunc(route, s.imports)
	}
}

var proposalKey = regexp.MustCompile("^[0-9a-f]{16}$")

func (s *Server) imports(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	path := r.URL.Path
	if path == "/imports" {
		s.page(w, "imports.html", nil)
		return
	}
	if path == "/api/imports" || path == "/api/imports/count" {
		v, e := s.Imports.List(ctx, r.Host, strings.HasSuffix(path, "/count"))
		if e != nil {
			problem(w, e)
			return
		}
		respond(w, 200, v)
		return
	}
	i, e := s.DB.Instance(ctx, pathID(r))
	if e != nil {
		problem(w, e)
		return
	}
	if !i.Bool("enabled") {
		fail(w, 409, "instance disabled")
		return
	}
	var out any
	if cid := r.PathValue("command_id"); cid != "" {
		n, err := strconv.ParseInt(cid, 10, 64)
		if err != nil || n < 1 {
			fail(w, 422, "invalid command")
			return
		}
		out, e = s.Imports.Status(ctx, i, n)
	} else {
		v := arr.Object{"download_id": r.URL.Query().Get("download_id")}
		if r.Method == "POST" {
			var ok bool
			v, ok = object(r)
			if !ok {
				fail(w, 422, "invalid request")
				return
			}
		}
		id := v.String("download_id")
		if strings.TrimSpace(id) == "" || utf8.RuneCountInString(id) > 200 {
			fail(w, 422, "invalid download")
			return
		}
		if r.Method == "GET" {
			out, e = s.Imports.Preview(ctx, i, id)
		} else {
			discard := strings.HasSuffix(path, "/discard")
			block := true
			tok := v.String("confirmation_token")
			key := v.String("proposal_key")
			if x, ok := v["blocklist"]; ok {
				block, ok = x.(bool)
				if !ok {
					fail(w, 422, "invalid blocklist")
					return
				}
			}
			if tok == "" || !discard && !proposalKey.MatchString(key) {
				fail(w, 422, "invalid confirmation")
				return
			}
			var o arr.Object
			o, e = s.Imports.Action(ctx, i, id, tok, key, discard, block)
			if o != nil {
				out = o
			}
		}
	}
	code := 200
	if e != nil {
		var p *store.Problem
		if errors.As(e, &p) {
			fail(w, p.Code, p.Detail)
			return
		}
		code = imports.Code(e)
		if out == nil || r.Method == "GET" {
			fail(w, code, map[int]string{409: "Review the download again. It changed, is busy or the confirmation expired.", 502: "Upstream request failed", 503: "Service unavailable", 504: "Request timed out"}[code])
			return
		}
	}
	data, err := json.Marshal(out)
	if err != nil {
		fail(w, 502, "invalid response")
		return
	}
	if strings.Contains(string(data), i.Client.Key) && len(i.Client.Key) > 7 {
		fail(w, 502, "unsafe response")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	w.Write(data)
}
