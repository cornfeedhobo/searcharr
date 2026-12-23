package imports

import (
	"context"
	"errors"
	"fmt"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/cornfeedhobo/searcharr/internal/store"
	"strings"
	"time"
)

var conflict = errors.New("download changed, busy or confirmation expired")
var malformed = &arr.Failure{Code: 502}

type guard struct {
	discard bool
	until   time.Time
	prior   map[int64]bool
}

func Code(e error) int {
	if errors.Is(e, conflict) {
		return 409
	}
	switch arr.Status(e) {
	case 503:
		return 503
	case 504:
		return 504
	}
	return 502
}
func (s *Service) valid(k key, tok, revision string) bool {
	t, ok := s.tokens[tok]
	return ok && t.k == k && t.revision == revision && s.now().Before(t.until)
}
func (s *Service) begin(k key, tok, revision string) (guard, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.guards[k]
	if !s.now().Before(g.until) {
		delete(s.guards, k)
		g = guard{}
	}
	if !s.valid(k, tok, revision) || g.discard || s.busy[k] {
		return g, conflict
	}
	s.busy[k] = true
	return g, nil
}
func (s *Service) consume(ctx context.Context, i store.Instance, k key, tok string) error {
	s.edits.Lock()
	defer s.edits.Unlock()
	latest, e := s.db.Instance(ctx, k.id)
	if e != nil || !latest.Bool("enabled") || latest.Revision() != i.Revision() {
		return conflict
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.valid(k, tok, i.Revision()) {
		return conflict
	}
	for id, t := range s.tokens {
		if t.k == k {
			delete(s.tokens, id)
		}
	}
	delete(s.caches, k.id)
	return nil
}
func (s *Service) Action(ctx context.Context, i store.Instance, id, tok, proposal string, discard, blocklist bool) (arr.Object, error) {
	k := key{i.ID(), id}
	g, e := s.begin(k, tok, i.Revision())
	if e != nil {
		return nil, e
	}
	defer func() { s.mu.Lock(); delete(s.busy, k); s.mu.Unlock() }()
	d, e := live(ctx, i, id)
	if e != nil {
		return nil, e
	}
	var p Proposal
	paths := map[string]bool{}
	if !discard {
		p, e = s.probe(ctx, i, d)
		if e != nil {
			return nil, e
		}
		if !p.Importable || p.Key != proposal {
			return nil, conflict
		}
		for _, file := range p.files {
			path := file.String("path")
			if strings.TrimSpace(path) == "" {
				return nil, conflict
			}
			paths[path] = true
		}
	}
	commands, e := i.Client.List(ctx, "/command")
	if e != nil {
		return nil, e
	}
	prior := map[int64]bool{}
	newMatch, running := false, false
	for _, cmd := range commands {
		if !strings.EqualFold(cmd.String("name"), "ManualImport") {
			continue
		}
		commandID := cmd.Int("id")
		prior[commandID] = true
		status := strings.ToLower(cmd.String("status"))
		active := status == "queued" || status == "started"
		files := cmd.Obj("body").Rows("files")
		if active && len(files) == 0 {
			return nil, conflict
		}
		for _, f := range files {
			same := f.String("downloadId") == id
			if same && commandID > 0 && !g.prior[commandID] {
				newMatch = true
			}
			if active && (same || paths[f.String("path")] || f.String("downloadId") == "") {
				running = true
			}
		}
	}
	if !g.until.IsZero() {
		if !newMatch {
			return nil, conflict
		}
		s.mu.Lock()
		delete(s.guards, k)
		s.mu.Unlock()
	}
	if running {
		return nil, conflict
	}
	if e = s.consume(ctx, i, k, tok); e != nil {
		return nil, e
	}
	sent := s.now()
	var reply arr.Object
	out := arr.Object{"download_id": id, "title": store.Redact(d.Title, i.Client.Key)}
	if discard {
		path := fmt.Sprintf("/queue/%d?removeFromClient=true&blocklist=%t&skipRedownload=false&changeCategory=false", d.Queues[0], blocklist)
		e = i.Client.Call(ctx, "DELETE", path, nil, nil, 0)
		out["blocklist"] = blocklist
		out["queue_id"] = d.Queues[0]
	} else {
		body := arr.Object{"name": "ManualImport", "importMode": "auto", "files": p.files}
		e = i.Client.Call(ctx, "POST", "/command", body, &reply, 30*time.Second)
		out["files"] = len(p.files)
		out["target"] = p.Target
		out["command_id"] = nil
	}
	end, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if e != nil && !arr.Unknown(e) {
		if discard && arr.Status(e) == 404 {
			return nil, conflict
		}
		return nil, e
	}
	s.edits.Lock()
	defer s.edits.Unlock()
	unknown := arr.Unknown(e)
	if !discard {
		current, err := s.db.Instance(end, i.ID())
		unknown = unknown || err != nil || current.Revision() != i.Revision() || reply.Int("id") <= 0
	}
	s.mu.Lock()
	delete(s.caches, k.id)
	state := "discarded"
	if unknown {
		state = "uncertain"
		s.guards[k] = guard{discard, s.now().Add(600 * time.Second), prior}
		out["state"] = state
		out["message"] = "Action may have reached the app. Inspect its queue before retrying."
	} else if !discard {
		state = "sent"
		cid := reply.Int("id")
		out["state"] = state
		out["command_id"] = cid
		out["message"] = "Import submitted"
		for key, t := range s.tracked {
			if s.now().Sub(t.sent) > 24*time.Hour {
				delete(s.tracked, key)
			}
		}
		s.tracked[command{i.ID(), cid}] = &tracking{id, i.Revision(), sent, false}
	}
	s.mu.Unlock()
	kind := "import"
	if discard {
		kind = "discard"
	}
	s.db.Log(end, i.ID(), i.String("name"), "info", kind, kind+" "+state, i.Client.Key)
	if unknown && discard {
		out["detail"] = out["message"]
		if arr.Status(e) != 504 {
			e = malformed
		}
		return out, e
	}
	return out, nil
}
