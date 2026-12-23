package checked

import (
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"regexp"
	"slices"
	"strings"
)

type Bound struct{ Default, Min, Max int }

var Bounds = map[string]Bound{"release_timeout_seconds": {120, 10, 600}, "time_budget_minutes": {25, 1, 1440}, "dry_run_max_releases": {100, 1, 1000}, "search_again_after_days": {7, 1, 365}, "year_tolerance": {1, 0, 10}, "prefix_min_length": {6, 1, 50}, "word_min_core_words": {2, 1, 10}, "suffix_year_tolerance": {1, 0, 10}, "reject_days_before_air": {365, 0, 36500}, "note_days_before_air": {14, 0, 36500}}
var Switches = strings.Fields("skip_existing_file count_release_dates veto_other_movie no_year_needs_exact prefix_match word_match veto_other_series check_suffix veto_namesake check_episode_title untitled_after_other_episode")
var code = regexp.MustCompile("^[A-Z]{2,3}$")

func Settings(input arr.Object) (arr.Object, bool) {
	out := arr.Object{}
	ok := true
	for k, b := range Bounds {
		out[k] = b.Default
		if v, exists := input[k]; exists {
			n := input.Int(k)
			if v != nil && ((float64(n) == v) || (int(n) == v) || (n == v)) && int(n) >= b.Min && int(n) <= b.Max {
				out[k] = int(n)
			} else {
				ok = false
			}
		}
	}
	for _, k := range Switches {
		out[k] = true
		if v, exists := input[k]; exists {
			if b, yes := v.(bool); yes {
				out[k] = b
			} else {
				ok = false
			}
		}
	}
	codes := strings.Fields("AU US UK GB DE CO CA NZ FR ES IT NL SE DK NO JP KR MX BR AR IN IL")
	if raw, set := input["country_codes"]; set {
		var in []string
		switch v := raw.(type) {
		case nil:
		case string:
			in = strings.Fields(strings.NewReplacer(",", " ", ";", " ").Replace(v))
		case []any:
			for _, x := range v {
				s, valid := x.(string)
				if !valid {
					ok = false
				}
				in = append(in, s)
			}
		case []string:
			in = v
		default:
			ok = false
		}
		clean := []string{}
		for _, s := range in {
			s = strings.ToUpper(strings.TrimSpace(s))
			if s == "" {
				continue
			}
			if !code.MatchString(s) {
				ok = false
				break
			}
			if !slices.Contains(clean, s) {
				clean = append(clean, s)
			}
		}
		if ok {
			codes = clean
		}
	}
	out["country_codes"] = codes
	return out, ok
}
