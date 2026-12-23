package checked

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"golang.org/x/text/unicode/norm"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

var transliterate = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss")

func ascii(s string) string {
	return strings.Map(func(r rune) rune {
		if r > 127 {
			return -1
		}
		return unicode.ToLower(r)
	}, norm.NFKD.String(s))
}
func letters(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}
func compact(s string) string { return letters(ascii(strings.ReplaceAll(s, "&", "and"))) }
func variants(names []string) []string {
	var out []string
	for _, s := range names {
		for _, v := range []string{strings.ToLower(s), transliterate.Replace(strings.ToLower(s))} {
			for _, amp := range []string{"and", "und"} {
				n := letters(ascii(strings.ReplaceAll(v, "&", amp)))
				if n != "" && !slices.Contains(out, n) {
					out = append(out, n)
				}
			}
		}
	}
	return out
}
func names(o arr.Object) []string {
	a := []string{o.String("title"), o.String("originalTitle")}
	for _, k := range []string{"alternateTitles", "alternateSeriesTitles"} {
		for _, v := range o.Rows(k) {
			a = append(a, v.String("title"))
		}
	}
	return a
}

var extension = regexp.MustCompile(`\.[a-zA-Z0-9]{2,4}$`)

func Existing(title string, file arr.Object) bool {
	n := compact(title)
	if n == "" {
		return false
	}
	if compact(file.String("sceneName")) == n {
		return true
	}
	for _, k := range []string{"relativePath", "originalFilePath"} {
		v := path.Base(strings.ReplaceAll(file.String(k), "\\", "/"))
		if compact(extension.ReplaceAllString(v, "")) == n {
			return true
		}
	}
	return false
}
func list(v any) []string {
	var a []string
	switch x := v.(type) {
	case []string:
		return slices.Clone(x)
	case []any:
		for _, s := range x {
			if v, ok := s.(string); ok && v != "" {
				a = append(a, v)
			}
		}
	case string:
		if x != "" {
			a = append(a, x)
		}
	}
	return a
}
func Fingerprint(app string, s arr.Object) string {
	keys := "skip_existing_file dry_run_max_releases "
	if app == "sonarr" {
		keys += "country_codes suffix_year_tolerance reject_days_before_air note_days_before_air veto_other_series check_suffix veto_namesake check_episode_title untitled_after_other_episode"
	} else {
		keys += "year_tolerance prefix_min_length word_min_core_words count_release_dates veto_other_movie no_year_needs_exact prefix_match word_match"
	}
	v := arr.Object{}
	for _, k := range strings.Fields(keys) {
		v[k] = s[k]
	}
	if app == "sonarr" {
		codes := list(s["country_codes"])
		slices.Sort(codes)
		v["country_codes"] = codes
	}
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}
