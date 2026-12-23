package search

import (
	"context"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"github.com/cornfeedhobo/searcharr/internal/store"
	"time"
)

type Target struct {
	ID, Series, Season, Profile   int64
	Kind, Key, Title, Fingerprint string
	Air                           time.Time
	Score                         int64
	Anime                         bool
}
type selection struct {
	downloading  map[int64]bool
	inst         store.Instance
	limit        int
	now          time.Time
	force, fresh bool
	profiles     map[int64]arr.Object
	progress     store.Progress
	warn         string
}

func (s *selection) refresh(ctx context.Context, d *store.DB) error {
	shared := arr.Object{}
	var profiles []arr.Object
	for _, k := range []string{"qualityprofile", "customformat", "releaseprofile", "qualitydefinition", "config/indexer"} {
		if k == "config/indexer" {
			v, e := s.inst.Client.Get(ctx, "/"+k, time.Minute)
			if e != nil {
				return nil
			}
			shared[k] = v
			continue
		}
		v, e := s.inst.Client.List(ctx, "/"+k, time.Minute)
		if e != nil {
			return nil
		}
		if k == "qualityprofile" {
			profiles = v
			continue
		}
		shared[k] = v
	}
	rules := sharedRules(shared)
	current := arr.Object{}
	s.profiles = map[int64]arr.Object{}
	for _, p := range profiles {
		n := p.Int("id")
		if n == 0 {
			return nil
		}
		current[arr.ID(n)] = fingerprint(p, rules)
		s.profiles[n] = p
	}
	if e := d.Profiles(ctx, s.inst, current); e != nil {
		return e
	}
	s.fresh = true
	s.inst.Object["profile_fingerprints"] = current
	if s.inst.Obj("profile_fingerprints_baseline") == nil {
		s.inst.Object["profile_fingerprints_baseline"] = current
	}
	return nil
}
func (s *selection) eligible(t *Target, monitored bool) bool {
	if s.downloading[t.ID] {
		return false
	}
	i := s.inst
	mode := i.String("checked_search")
	profile := arr.ID(t.Profile)
	t.Fingerprint = i.Obj("profile_fingerprints").String(profile)
	if mode != "off" && s.progress.Pauses[t.Key] {
		return false
	}
	if mode == "dry_run" {
		for _, fp := range s.progress.Rounds[t.Key] {
			if fp == t.Fingerprint || t.Fingerprint == "" {
				return false
			}
		}
		return true
	}
	keys := []string{t.Key}
	if t.Series > 0 {
		if t.Kind == "episode" && t.Key == "ep:"+arr.ID(t.ID) {
			keys = append(keys, "sea:"+arr.ID(t.Series)+":"+arr.ID(t.Season), "ser:"+arr.ID(t.Series))
		}
		if t.Key == "upg:"+arr.ID(t.ID) || t.Kind == "season" && t.Key == seasonKey(*t) {
			keys = append(keys, "upg:"+arr.ID(t.ID), seasonKey(*t))
			if t.Kind == "season" {
				keys = append(keys, holdKey(*t))
			}
		}
	}
	for _, k := range keys {
		b, ok := s.progress.Blocks[k]
		if !ok {
			continue
		}
		if k != t.Key && t.Key == "ep:"+arr.ID(t.ID) && !t.Air.IsZero() && t.Air.Add(time.Duration(i.Int("hours_after_release"))*time.Hour).After(b.At) {
			continue
		}
		fp := b.Fingerprint
		if fp == "" {
			fp = i.Obj("profile_fingerprints_baseline").String(profile)
		}
		if i.Bool("search_again_after_profile_change") && fp != "" && t.Fingerprint != "" && fp != t.Fingerprint {
			continue
		}
		retry := time.Duration(i.Int("retry_hours")) * time.Hour
		days := time.Duration(i.Obj("checked_search_settings").Int("search_again_after_days")) * 24 * time.Hour
		if days == 0 {
			days = 7 * 24 * time.Hour
		}
		if b.Grab && !monitored {
			retry = days
		} else if b.Empty {
			if retry == 0 || days < retry {
				retry = days
			}
		} else if s.force {
			continue
		}
		if retry == 0 || s.now.Before(b.At.Add(retry)) {
			return false
		}
	}
	return true
}
func seasonKey(t Target) string { return "upg:sea:" + arr.ID(t.Series) + ":" + arr.ID(t.Season) }
func holdKey(t Target) string   { return "upg:sea-hold:" + arr.ID(t.Series) + ":" + arr.ID(t.Season) }
