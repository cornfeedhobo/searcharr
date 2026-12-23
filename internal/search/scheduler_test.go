package search

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

func TestSchedule(t *testing.T) {
	noon := time.Date(2026, 10, 14, 12, 0, 0, 0, time.UTC)
	if !due(noon, noon.Add(-time.Hour), 15*time.Minute).Equal(noon.Add(30*time.Second)) || !due(noon, noon.Add(-30*time.Minute), time.Hour).Equal(noon.Add(30*time.Minute)) || !quiet(noon.Add(11*time.Hour), "23:00", "06:00") || quiet(noon.Add(18*time.Hour), "23:00", "06:00") {
		t.Fatal("restart cadence or quiet window")
	}
	z, _ := time.LoadLocation("America/Chicago")
	for _, hour := range []int{6, 7} {
		now := time.Date(2026, 11, 1, hour, 30, 0, 0, time.UTC)
		if !quiet(now.In(z), "23:00", "06:00") || quiet(now.In(z), "01:30", "01:30") || !due(now, now.Add(-time.Hour), 15*time.Minute).Equal(now.Add(30*time.Second)) {
			t.Fatal("DST")
		}
	}
	if quiet(time.Now(), "", "12:00") {
		t.Fatal("missing bound")
	}
	synctest.Test(t, func(t *testing.T) {
		var g, other gate
		ctx := t.Context()
		start := time.Now()
		take := func(c context.Context, g *gate, delay int64) bool {
			slot := g.reserve(c, 2, time.Hour, time.Duration(delay)*time.Second)
			return slot != nil
		}
		if !take(ctx, &g, 2) {
			t.Fatal()
		}
		done := make(chan bool, 1)
		go func() { done <- take(ctx, &g, 2) }()
		time.Sleep(1999 * time.Millisecond)
		synctest.Wait()
		if len(done) != 0 {
			t.Fatal("early")
		}
		time.Sleep(time.Millisecond)
		if !<-done || time.Since(start) != 2*time.Second || !take(ctx, &other, 2) || take(ctx, &g, 0) {
			t.Fatal("cap")
		}
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		if take(cancelled, &other, 2) || !take(ctx, &other, 0) {
			t.Fatal("wait")
		}
		time.Sleep(time.Hour)
		if !take(ctx, &g, 0) {
			t.Fatal("did not expire")
		}
	})
}
