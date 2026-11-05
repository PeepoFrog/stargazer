package multifilter

import (
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type fileChoice struct {
	Filter, URI string
	Wavelength  float64
}

var fitsFilterRE = regexp.MustCompile(`(?i)^F([0-9]{3,4})W$`)

func parseCSV(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var out []string
	for _, t := range strings.Split(s, ",") {
		t = strings.ToUpper(strings.TrimSpace(t))
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

func findObservationFilters(rows []map[string]any, observation string) []fileChoice {
	byFilter := map[string]fileChoice{}
	prefix := strings.ToLower(strings.TrimSpace(observation)) + "_"
	for _, row := range rows {
		uri, ok := row["dataURL"].(string)
		if !ok || !strings.HasPrefix(uri, "mast:JWST/product/") {
			continue
		}
		filename := strings.ToLower(path.Base(uri))
		if !strings.HasPrefix(filename, prefix) || !strings.HasSuffix(filename, "_i2d.fits") {
			continue
		}
		filter := strings.ToUpper(strings.TrimSuffix(strings.TrimPrefix(filename, prefix), "_i2d.fits"))
		match := fitsFilterRE.FindStringSubmatch(filter)
		if match == nil {
			continue
		}
		v, err := strconv.Atoi(match[1])
		if err != nil {
			continue
		}
		candidate := fileChoice{Filter: filter, URI: uri, Wavelength: float64(v) / 100}
		// All candidates in one observation family should be unique by filter.
		// If duplicated, choose a stable URI for reproducible rendering.
		if previous, exists := byFilter[filter]; !exists || candidate.URI < previous.URI {
			byFilter[filter] = candidate
		}
	}
	out := make([]fileChoice, 0, len(byFilter))
	for _, v := range byFilter {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Wavelength < out[j].Wavelength })
	return out
}

// ParseCSV parses filter identifiers for optional explicit color groups.
func ParseCSV(s string) []string { return parseCSV(s) }
