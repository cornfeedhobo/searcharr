package search

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/cornfeedhobo/searcharr/internal/arr"
)

// Profile fingerprints track approval rules. Labels and sorting preferences do not affect eligibility.
func canonical(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		panic(err)
	} // Only JSON values from the API.
	return strings.TrimSuffix(b.String(), "\n")
}

func ordered[T any](rows []T) []T {
	if len(rows) == 0 {
		return []T{}
	}
	slices.SortFunc(rows, func(a, b T) int { return strings.Compare(canonical(a), canonical(b)) })
	return rows
}
func qualities(p arr.Object) []arr.Object {
	out := []arr.Object{}
	for _, q := range p.Rows("items") {
		out = append(out, arr.Object{"id": q["id"], "allowed": q["allowed"], "quality": q.Obj("quality")["id"], "items": qualities(q)})
	}
	return out
}
func terms(raw any, subtitles bool) []string {
	out := []string{}
	switch x := raw.(type) {
	case string:
		for _, t := range strings.Split(x, ",") {
			if strings.TrimSpace(t) == "" {
				continue
			}
			if subtitles {
				t = strings.ToLower(t)
			} else {
				t = strings.TrimSpace(t)
			}
			out = append(out, t)
		}
	case []any:
		for _, v := range x {
			if t, ok := v.(string); ok {
				out = append(out, t)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
func sizeLimit(raw any) any {
	n, ok := raw.(float64)
	if !ok || n == 0 {
		return nil
	}
	// The reference uses floating-point JSON even for integral size limits.
	s := strconv.FormatFloat(n, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return json.Number(s)
}
func sharedRules(raw arr.Object) arr.Object {
	var formats, releases, defs []arr.Object
	for _, format := range raw.Rows("customformat") {
		var specs []arr.Object
		for _, spec := range format.Rows("specifications") {
			fields := arr.Object{}
			for _, f := range spec.Rows("fields") {
				name := f.String("name")
				if f["name"] == nil {
					name = "None"
				}
				fields[name] = f["value"]
			}
			specs = append(specs, arr.Object{"implementation": spec["implementation"], "negate": spec["negate"], "required": spec["required"], "fields": fields})
		}
		formats = append(formats, arr.Object{"id": format["id"], "specifications": ordered(specs)})
	}
	for _, r := range raw.Rows("releaseprofile") {
		tags, _ := r["tags"].([]any)
		releases = append(releases, arr.Object{"enabled": r["enabled"], "indexerId": r["indexerId"], "required": terms(r["required"], false), "ignored": terms(r["ignored"], false), "tags": ordered(slices.Clone(tags))})
	}
	for _, d := range raw.Rows("qualitydefinition") {
		defs = append(defs, arr.Object{"quality": d.Obj("quality")["id"], "minSize": sizeLimit(d["minSize"]), "maxSize": sizeLimit(d["maxSize"])})
	}
	if defs == nil {
		defs = []arr.Object{}
	}
	slices.SortFunc(defs, func(a, b arr.Object) int {
		x, y := a.Int("quality"), b.Int("quality")
		switch {
		case x == y:
			return strings.Compare(canonical(a), canonical(b))
		case y == 0 || x > 0 && x < y:
			return -1
		default:
			return 1
		}
	})
	cfg := raw.Obj("config/indexer")
	subs := []string{}
	if !cfg.Bool("allowHardcodedSubs") {
		subs = terms(cfg.String("whitelistedHardcodedSubs"), true)
	}
	indexer := arr.Object{"minimumAge": cfg["minimumAge"], "maximumSize": cfg["maximumSize"], "retention": cfg["retention"], "allowHardcodedSubs": cfg["allowHardcodedSubs"], "whitelistedHardcodedSubs": subs}
	return arr.Object{"customFormats": ordered(formats), "releaseProfiles": ordered(releases), "qualityDefinitions": defs, "indexerConfig": indexer}
}
func fingerprint(p, rules arr.Object) string {
	var scores [][2]any
	for _, f := range p.Rows("formatItems") {
		scores = append(scores, [2]any{f["format"], f["score"]})
	}
	profile := arr.Object{"items": qualities(p), "formatItems": ordered(scores), "language": p.Obj("language")["id"]}
	for _, k := range []string{"cutoff", "upgradeAllowed", "minFormatScore", "cutoffFormatScore", "minUpgradeFormatScore"} {
		profile[k] = p[k]
	}
	if rules == nil {
		rules = sharedRules(nil)
	}
	payload := maps.Clone(rules)
	payload["profile"] = profile
	sum := sha256.Sum256([]byte(canonical(payload)))
	return hex.EncodeToString(sum[:8])
}
