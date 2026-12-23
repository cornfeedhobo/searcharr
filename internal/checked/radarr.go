package checked

import (
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"slices"
	"strconv"
	"strings"
)

func within(a, b, d int64) bool { return a >= b-d && a <= b+d }
func words(s string) []string {
	return strings.FieldsFunc(ascii(strings.ReplaceAll(transliterate.Replace(strings.ToLower(s)), "&", " und ")), func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') })
}
func wordMatch(titles, parsed []string, min int) bool {
	all := words(strings.Join(parsed, " "))
	for _, t := range titles {
		n := 0
		ok := true
		for _, w := range words(t) {
			if !slices.Contains(all, w) {
				ok = false
				break
			}
			if !strings.Contains(" the a an der die das and und of le la les el il ", " "+w+" ") {
				n++
			}
		}
		if ok && n >= min {
			return true
		}
	}
	return false
}
func Movie(s, m, p, r arr.Object) []string {
	var why []string
	info := p.Obj("parsedMovieInfo")
	year := info.Int("year")
	mapped := p.Obj("movie").Int("id")
	if year > 0 {
		valid := false
		if m.Int("year") > 0 || m.Int("secondaryYear") > 0 {
			for _, k := range []string{"year", "secondaryYear"} {
				if m.Int(k) > 0 && within(year, m.Int(k), s.Int("year_tolerance")) {
					valid = true
				}
			}
			if s.Bool("count_release_dates") {
				for _, k := range []string{"inCinemas", "digitalRelease", "physicalRelease"} {
					if str := m.String(k); len(str) >= 4 {
						date, _ := strconv.ParseInt(str[:4], 10, 64)
						valid = valid || within(year, date, s.Int("year_tolerance"))
					}
				}
			}
		}
		if !valid {
			why = append(why, "year")
		}
		if s.Bool("veto_other_movie") && mapped > 0 && mapped != m.Int("id") {
			why = append(why, "other movie")
		}
	}
	titles := names(m)
	parsed := list(info["movieTitles"])
	if len(parsed) == 0 {
		parsed = list(info["movieTitle"])
	}
	if len(parsed) == 0 {
		parsed = list(r["movieTitles"])
	}
	exact := mapped > 0 && mapped == m.Int("id")
	loose := false
	pv := variants(parsed)
	for _, a := range variants(titles) {
		for _, b := range pv {
			exact = exact || a == b
			loose = loose || s.Bool("prefix_match") && min(len(a), len(b)) >= int(s.Int("prefix_min_length")) && (strings.HasPrefix(a, b) || strings.HasPrefix(b, a))
		}
	}
	if !exact {
		if year == 0 && s.Bool("no_year_needs_exact") {
			why = append(why, "title without year")
		} else if !loose && !(s.Bool("word_match") && wordMatch(titles, parsed, int(s.Int("word_min_core_words")))) {
			why = append(why, "title")
		}
	}
	if s.Bool("skip_existing_file") && Existing(r.String("title"), m.Obj("movieFile")) {
		why = append(why, "existing file")
	}
	return why
}
