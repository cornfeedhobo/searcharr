package web

import (
	"encoding/csv"
	"fmt"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"net/http"
	"strings"
)

func (s *Server) checkedRoutes() {
	s.HandleFunc("GET /checked-search", s.views)
	s.HandleFunc("GET /api/checked-search", s.views)
	s.HandleFunc("GET /api/checked-search.csv", s.export)
	s.HandleFunc("POST /api/instances/{id}/checked-search/reset-dry-run", func(w http.ResponseWriter, r *http.Request) {
		s.edits.Lock()
		defer s.edits.Unlock()
		i, e := s.DB.ResetRound(r.Context(), pathID(r))
		if e != nil {
			problem(w, e)
			return
		}
		s.Imports.Invalidate(i.ID())
		s.Jobs.Reload(i)
		respond(w, 200, arr.Object{"status": "reset", "dry_run_round_started_at": i.Object["dry_run_round_started_at"]})
	})
}
func cell(x any) string {
	if x == nil {
		return ""
	}
	var s string
	if a, ok := x.([]any); ok {
		for j, v := range a {
			if j > 0 {
				s += " · "
			}
			s += fmt.Sprint(v)
		}
	} else {
		s = fmt.Sprint(x)
	}
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}
func (s *Server) export(w http.ResponseWriter, r *http.Request) {
	f, ok := filters(r, "checked-search")
	if !ok {
		fail(w, 422, "invalid filter")
		return
	}
	f.Limit = 0
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="checked-search.csv"`)
	cw := csv.NewWriter(w)
	cw.Write(strings.Split("time,instance,mode,title,outcome,release,indexer,score,size,quality,verdict,reasons,notes,chosen,arr_would_grab", ","))
	_, e := s.DB.Read(r.Context(), f, func(o arr.Object) error {
		candidates := o.Rows("candidates")
		if len(candidates) == 0 {
			candidates = []arr.Object{{"reasons": o["error_message"]}}
		}
		for _, c := range candidates {
			row := []string{}
			for _, k := range []string{"created_at", "instance_name", "mode", "title", "outcome"} {
				row = append(row, cell(o[k]))
			}
			for _, k := range []string{"title", "indexer", "score", "size", "quality", "verdict", "reasons", "notes", "chosen", "arr_choice"} {
				row = append(row, cell(c[k]))
			}
			if e := cw.Write(row); e != nil {
				return e
			}
		}
		return r.Context().Err()
	})
	if e != nil {
		if r.Context().Err() == nil {
			panic(http.ErrAbortHandler)
		}
		return
	}
	cw.Flush()
}
