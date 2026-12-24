package web

import (
	"fmt"
	"github.com/cornfeedhobo/searcharr/internal/store"
	"net/http"
	"time"
)

func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	debug, ok := boolean(r, "debug")
	if !ok {
		fail(w, 422, "invalid debug")
		return
	}
	info, _ := r.Context().Value(sessionKey{}).(sessionInfo)
	expired := func() bool {
		return !s.AuthDisabled && (!s.Now().Before(info.expires) || s.version(r.Context()) != info.version)
	}
	events, unsubscribe := s.DB.Subscribe(debug)
	defer unsubscribe()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	control := http.NewResponseController(w)
	send := func(line string) bool {
		control.SetWriteDeadline(time.Now().Add(5 * time.Second))
		_, err := fmt.Fprint(w, line, "\n\n")
		e := control.Flush()
		control.SetWriteDeadline(time.Time{})
		return err == nil && e == nil
	}
	if !send(": connected") {
		return
	}
	idle := time.NewTicker(30 * time.Second)
	defer idle.Stop()
	check := time.NewTicker(time.Second)
	defer check.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.ctx.Done():
			return
		case <-s.DB.Done():
			return
		case <-check.C:
			if expired() {
				return
			}
		case <-idle.C:
			if !send(": keepalive") {
				return
			}
		case ev := <-events:
			if expired() || !send("data: "+store.Marshal(ev)) {
				return
			}
		}
	}
}
