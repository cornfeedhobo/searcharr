package checked

import (
	"github.com/cornfeedhobo/searcharr/internal/arr"
	"math"
	"regexp"
	"slices"
	"strings"
)

var stopTokens = strings.Fields("4k uhd sd web webdl web-dl webrip web-rip webhd hdtv pdtv sdtv dsr dsrip satrip dvb dvbrip bluray blu-ray bdrip brrip bdremux remux dvdrip dvd dvd5 dvd9 dvdr hdrip tvrip vhsrip german deutsch ger eng english multi multi3 dual dl dubbed subbed nordic italian ita french truefrench vostfr vf vff vfq spanish esp spa castellano latino polish pl russian rus turkish tur dutch swedish danish norwegian finnish japanese jap korean kor chinese chs cht hindi arabic portuguese por en-gr proper repack rerip real internal readnfo limited uncut uncensored extended complete dc ws hdr hdr10 hdr10plus dv dovi sdr 10bit 8bit hevc avc x264 x265 h264 h265 xvid divx aac aac2 ac3 dd dd2 dd5 ddp ddp2 ddp5 eac3 dts atmos truehd flac opus mp3 amzn nf dsnp atvp hmax hulu pcok pmtp itv itvx iplayer rte stan crav roku tubi joyn rtlplus tvnow ard zdf arte mdr ndr wdr swr mtod tving wavve viu wetv funi adn")
var hardTokens = strings.Fields("4k uhd webdl web-dl webrip web-rip webhd hdtv pdtv sdtv dsrip satrip dvbrip bluray blu-ray bdrip brrip bdremux remux dvdrip dvd5 dvd9 dvdr hdrip tvrip vhsrip hevc avc x264 x265 h264 h265 xvid divx")
var tags = strings.Fields("doku docu anime ml fs dtsma disneyhd netflixhd amazonhd hdtvrip")
var stopWords = strings.Fields("the a an of and or in on at to for is it its with from by as der das den dem des ein eine einer eines und im zum zur von vom mit auf fuer ist le la les el il du un une et")
var placeholders = strings.Fields("episode episodes ep folge teil part chapter kapitel episodio capitulo afl aflevering avsnitt jakso odcinek bolum tba tbd unknown untitled final finale")
var marker = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])s\d{1,4}[ ._-]?e\d{1,4}(?:(?:[ ._-]?e|-)[0-9]{1,4})*(?:$|[^a-z0-9])`)
var resolution = regexp.MustCompile(`^[0-9]{3,4}[pi](?:-|$)`)
var tokenSplit = regexp.MustCompile(`[ ._\[\]()+]+`)
var alpha = regexp.MustCompile("[a-z]+")

func tail(title string, hard bool) string {
	loc := marker.FindStringIndex(title)
	if loc == nil {
		return ""
	}
	parts := tokenSplit.Split(strings.ToLower(title[loc[1]:]), -1)
	var result []string
	for _, p := range parts {
		prefix, _, _ := strings.Cut(p, "-")
		if resolution.MatchString(p) || slices.Contains(hardTokens, p) || slices.Contains(hardTokens, prefix) {
			return strings.Join(result, " ")
		}
		if slices.Contains(stopTokens, p) || slices.Contains(stopTokens, prefix) || slices.Contains(tags, p) {
			if !hard {
				return strings.Join(result, " ")
			}
			continue
		}
		result = append(result, p)
	}
	s := strings.Join(result, " ")
	if n := strings.LastIndex(s, "-"); n >= 0 {
		if !strings.Contains(s[n:], " ") {
			s = s[:n]
		}
	}
	return s
}
func titleWords(s string, filter bool) []string {
	s = strings.NewReplacer("'", "", "’", "", "‘", "", "\u0060", "", "´", "", "&", " and ").Replace(s)
	var out []string
	for _, w := range alpha.FindAllString(ascii(transliterate.Replace(strings.ToLower(s))), -1) {
		if slices.Contains(placeholders, w) || filter && (len(w) < 2 || slices.Contains(stopWords, w)) {
			continue
		}
		out = append(out, w)
	}
	return out
}
func untitled(title string) bool {
	return marker.MatchString(title) && len(titleWords(tail(title, false), false)) == 0 && len(titleWords(tail(title, true), false)) == 0
}

// Count matching blocks around the longest shared substring, with earliest ties.
func matches(a, b string) int {
	x, y, n := 0, 0, 0
	for i := 0; i < len(a); i++ {
		for j := 0; j < len(b); j++ {
			k := 0
			for i+k < len(a) && j+k < len(b) && a[i+k] == b[j+k] {
				k++
			}
			if k > n {
				x, y, n = i, j, k
			}
		}
	}
	if n == 0 {
		return 0
	}
	return n + matches(a[:x], b[:y]) + matches(a[x+n:], b[y+n:])
}
func similar(a, b string) bool {
	return a == b || min(len(a), len(b)) >= 5 && 40*matches(a, b) >= 17*(len(a)+len(b))
}
func contains(words []string, w string) bool {
	return slices.ContainsFunc(words, func(v string) bool { return similar(w, v) })
}
func episodeMatch(release string, show, episode arr.Object, all []arr.Object) (bool, bool) {
	series := titleWords(show.String("title"), true)
	tokens := func(s string) []string {
		return slices.DeleteFunc(titleWords(s, true), func(w string) bool {
			for _, a := range series {
				if len(a) >= 4 && (a == w || a == w[:len(w)-1] || a[:len(a)-1] == w) {
					return true
				}
			}
			return false
		})
	}
	target := tokens(episode.String("title"))
	if len(target) == 0 {
		return false, false
	}
	df := map[string]int{}
	titles := make([][]string, len(all))
	for j, ep := range all {
		titles[j] = tokens(ep.String("title"))
		seen := map[string]bool{}
		for _, w := range titles[j] {
			if !seen[w] {
				df[w]++
				seen[w] = true
			}
		}
	}
	freq := func(w string) int {
		if df[w] > 0 {
			return df[w]
		}
		n := 0
		for v, c := range df {
			if similar(w, v) {
				n += c
			}
		}
		return n
	}
	coverage := func(a, b []string) float64 {
		var total, found float64
		for _, w := range a {
			weight := math.Log(float64(len(all)+1) / (float64(freq(w)) + .5))
			total += weight
			if contains(b, w) {
				found += weight
			}
		}
		if total == 0 {
			return 0
		}
		return found / total
	}
	classify := func(raw string) int {
		words := tokens(raw)
		if len(words) < 2 {
			return 0
		}
		a, b := strings.Join(titleWords(raw, false), ""), strings.Join(titleWords(episode.String("title"), false), "")
		if coverage(words, target) >= .5 || coverage(target, words) >= .5 || min(len(a), len(b)) >= 8 && (strings.Contains(a, b) || strings.Contains(b, a)) {
			return 1
		}
		best, nBest, covered := 0, 0, map[string]bool{}
		long := false
		for j, title := range titles {
			if all[j].Int("id") == episode.Int("id") || coverage(title, words) < .99 {
				continue
			}
			unique := map[string]bool{}
			specific := 0
			big := false
			for _, w := range title {
				if !unique[w] && contains(words, w) {
					unique[w] = true
					if len(w) >= 4 && freq(w) <= 2 {
						specific++
						big = big || len(w) >= 6
					}
				}
			}
			for _, w := range words {
				if contains(title, w) {
					covered[w] = true
				}
			}
			if specific > best || specific == best && len(unique) > nBest {
				best, nBest, long = specific, len(unique), big
			}
		}
		if best > 0 && (nBest >= 2 || long) && 2*len(covered) >= len(words) {
			return -1
		}
		if nBest > 0 {
			return 0
		}
		return 2
	}
	v := classify(release)
	if v == 1 {
		return false, false
	}
	if v < 0 {
		return true, false
	}
	for j, c := range release {
		if c != '-' || j == 0 || j+1 >= len(release) {
			continue
		}
		a, b := release[:j], release[j+1:]
		if len(tokens(a)) < 2 || len(tokens(b)) < 2 {
			continue
		}
		l, r := classify(a), classify(b)
		if l != 1 && r != 1 && (l < 0 || r < 0) {
			return true, false
		}
	}
	return false, v == 2
}
