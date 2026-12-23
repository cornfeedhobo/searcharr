package web

import (
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"net/http"
	"strconv"
)

func triggerParams(r *http.Request) (string, bool, int) {
	k := param(r, "skill")
	if k == "" {
		k = "search_missing"
	}
	switch k {
	case "search_missing", "search_upgrades", "health_check", "verify_commands":
	default:
		return k, false, 400
	}
	f := param(r, "force")
	if f == "" {
		return k, true, 200
	}
	b, e := strconv.ParseBool(f)
	if e != nil {
		return k, false, 422
	}
	return k, b, 200
}
func (s *Server) trigger(w http.ResponseWriter, r *http.Request) {
	skill, force, code := triggerParams(r)
	if code == 200 {
		code = s.Jobs.Trigger(pathID(r), skill, force)
	}
	if code != 200 {
		fail(w, code, map[int]string{400: "unknown skill", 409: "job busy or disabled", 422: "invalid force", 404: "instance not found"}[code])
		return
	}
	respond(w, 200, arr.Object{"status": "triggered", "skill": skill})
}
