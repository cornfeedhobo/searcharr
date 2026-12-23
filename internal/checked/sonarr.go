package checked

import (
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var suffix = regexp.MustCompile(`(?i)[ ._-]+([\[(]?)([a-z]{2,3}|(?:18|19|20)[0-9]{2})[\])]?$`)

func splitSuffix(title string, s arr.Object, reference int64) (string, int64, string) {
	var year int64
	var country string
	for range 2 {
		parts := suffix.FindStringSubmatch(title)
		if parts == nil {
			break
		}
		if n, e := strconv.ParseInt(parts[2], 10, 64); e == nil {
			if year != 0 || reference != 0 && parts[1] == "" && !within(n, reference, 1) {
				break
			}
			year = n
		} else {
			upper := strings.ToUpper(parts[2])
			if country != "" || !slices.Contains(list(s["country_codes"]), upper) || reference != 0 && parts[1] == "" && parts[2] != upper {
				break
			}
			country = upper
		}
		rest := strings.TrimSuffix(title, parts[0])
		if strings.TrimSpace(rest) == "" {
			break
		}
		title = rest
	}
	return title, year, country
}
func namesake(parsed, release string, show arr.Object, all []arr.Object, s arr.Object) bool {
	_, y, c := splitSuffix(parsed, s, 0)
	if parsed == "" || y != 0 || c != "" {
		return false
	}
	year := show.Int("year")
	hasYear := slices.Contains(words(release), arr.ID(year))
	want := variants([]string{parsed})
	for _, other := range all {
		if other.Int("id") == show.Int("id") || hasYear && other.Int("year") != year {
			continue
		}
		for _, name := range names(other) {
			base, _, _ := splitSuffix(name, s, other.Int("year"))
			for _, value := range variants([]string{name, base}) {
				if slices.Contains(want, value) {
					return true
				}
			}
		}
	}
	return false
}
func Series(s, show, episode, p, r arr.Object) (why, notes []string) {
	mapped := p.Obj("series").Int("id")
	if s.Bool("veto_other_series") && mapped != 0 && mapped != show.Int("id") {
		why = append(why, "other series")
	}
	if s.Bool("check_suffix") {
		_, y, c := splitSuffix(p.Obj("parsedEpisodeInfo").String("seriesTitle"), s, 0)
		if y > 0 && show.Int("year") > 0 && !within(y, show.Int("year"), s.Int("suffix_year_tolerance")) {
			why = append(why, "year suffix")
		}
		if c != "" {
			ok := false
			for _, name := range names(show) {
				_, _, suffix := splitSuffix(name, s, 0)
				ok = ok || suffix == c
			}
			if !ok {
				why = append(why, "country suffix")
			}
		}
	}
	air, e := time.Parse(time.RFC3339, episode.String("airDateUtc"))
	published, f := time.Parse(time.RFC3339, r.String("publishDate"))
	if e == nil && f == nil {
		diff := air.Sub(published)
		days := int64(diff / (24 * time.Hour))
		if diff > time.Duration(s.Int("reject_days_before_air"))*24*time.Hour {
			why = append(why, "published too early")
		} else if days > 0 && days >= s.Int("note_days_before_air") {
			notes = append(notes, arr.ID(days)+" days before air")
		}
	}
	if s.Bool("skip_existing_file") && Existing(r.String("title"), episode.Obj("episodeFile")) {
		why = append(why, "existing file")
	}
	return
}
func subset(a, b []string) bool {
	if len(a) == 0 {
		return false
	}
	for _, v := range a {
		if !slices.Contains(b, v) {
			return false
		}
	}
	return true
}
