package multifilter

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// The FITS WCS (pixel coordinates are 1-based) is projected onto a common
// reference grid. Only celestial TAN/TAN-SIP WCS is supported. Unsupported
// projections/distortions fail closed rather than silently misaligning stars.
type tangentWCS struct {
	ra0, dec0      float64 // radians
	crpixX, crpixY float64
	cd, inv        [2][2]float64 // degrees / pixel and inverse
	a, b           []sipTerm
	frame          string
}
type sipTerm struct {
	i, j int
	c    float64
}

type reprojectionReport struct {
	Reference     string             `json:"reference_filter"`
	ReferenceGrid string             `json:"reference_grid"`
	Coverage      map[string]float64 `json:"per_filter_coverage_fraction"`
	Method        string             `json:"method"`
}

func cardFloat(h map[string]string, key string) (float64, error) {
	s, ok := h[key]
	if !ok {
		return 0, fmt.Errorf("missing WCS %s", key)
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(strings.ReplaceAll(strings.Trim(strings.TrimSpace(s), "'"), "D", "E"), "d", "E"), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("invalid WCS %s=%q", key, s)
	}
	return v, nil
}
func optionalCardFloat(h map[string]string, key string, d float64) (float64, error) {
	if _, ok := h[key]; !ok {
		return d, nil
	}
	return cardFloat(h, key)
}
func cardText(h map[string]string, key string) string {
	return strings.ToUpper(strings.Trim(strings.TrimSpace(h[key]), "' "))
}

func sipTerms(h map[string]string, prefix string) ([]sipTerm, error) {
	var result []sipTerm
	for key := range h {
		if !strings.HasPrefix(key, prefix+"_") {
			continue
		}
		// The order keyword is metadata, not a polynomial coefficient.
		if key == prefix+"_ORDER" {
			continue
		}
		var i, j int
		if _, err := fmt.Sscanf(key, prefix+"_%d_%d", &i, &j); err != nil {
			continue
		}
		if i < 0 || j < 0 || i+j > 12 {
			return nil, fmt.Errorf("SIP coefficient %s order unsupported", key)
		}
		c, err := cardFloat(h, key)
		if err != nil {
			return nil, err
		}
		if c != 0 {
			result = append(result, sipTerm{i, j, c})
		}
	}
	return result, nil
}
func polynomial(terms []sipTerm, u, v float64) float64 {
	out := 0.0
	for _, t := range terms {
		out += t.c * math.Pow(u, float64(t.i)) * math.Pow(v, float64(t.j))
	}
	return out
}

func parseTangentWCS(h map[string]string) (tangentWCS, error) {
	var w tangentWCS
	c1, c2 := cardText(h, "CTYPE1"), cardText(h, "CTYPE2")
	if (c1 != "RA---TAN" && c1 != "RA---TAN-SIP") || (c2 != "DEC--TAN" && c2 != "DEC--TAN-SIP") {
		return w, fmt.Errorf("unsupported WCS projection %s / %s (need RA---TAN[/SIP], DEC--TAN[/SIP])", c1, c2)
	}
	if unit := cardText(h, "CUNIT1"); unit != "" && unit != "DEG" {
		return w, fmt.Errorf("unsupported WCS CUNIT1=%s", unit)
	}
	if unit := cardText(h, "CUNIT2"); unit != "" && unit != "DEG" {
		return w, fmt.Errorf("unsupported WCS CUNIT2=%s", unit)
	}
	for key := range h {
		if strings.HasPrefix(key, "PV1_") || strings.HasPrefix(key, "PV2_") || key == "CPDIS1" || key == "CPDIS2" || key == "D2IMDIS1" || key == "D2IMDIS2" {
			return w, fmt.Errorf("unsupported additional WCS distortion %s", key)
		}
	}
	w.frame = cardText(h, "RADESYS")
	if w.frame == "" {
		w.frame = "ICRS"
	}
	if w.frame != "ICRS" {
		return w, fmt.Errorf("unsupported celestial reference frame %s", w.frame)
	}
	var err error
	if w.crpixX, err = cardFloat(h, "CRPIX1"); err != nil {
		return w, err
	}
	if w.crpixY, err = cardFloat(h, "CRPIX2"); err != nil {
		return w, err
	}
	ra, err := cardFloat(h, "CRVAL1")
	if err != nil {
		return w, err
	}
	dec, err := cardFloat(h, "CRVAL2")
	if err != nil {
		return w, err
	}
	if dec < -90 || dec > 90 {
		return w, errors.New("CRVAL2 outside declination range")
	}
	w.ra0, w.dec0 = ra*math.Pi/180, dec*math.Pi/180
	_, cd11 := h["CD1_1"]
	_, cd12 := h["CD1_2"]
	_, cd21 := h["CD2_1"]
	_, cd22 := h["CD2_2"]
	if cd11 || cd12 || cd21 || cd22 {
		if !cd11 || !cd12 || !cd21 || !cd22 {
			return w, errors.New("incomplete CD WCS matrix")
		}
		for i, key := range [4]string{"CD1_1", "CD1_2", "CD2_1", "CD2_2"} {
			v, err := cardFloat(h, key)
			if err != nil {
				return w, err
			}
			w.cd[i/2][i%2] = v
		}
	} else {
		sx, err := cardFloat(h, "CDELT1")
		if err != nil {
			return w, err
		}
		sy, err := cardFloat(h, "CDELT2")
		if err != nil {
			return w, err
		}
		pc11, err := optionalCardFloat(h, "PC1_1", 1)
		if err != nil {
			return w, err
		}
		pc12, err := optionalCardFloat(h, "PC1_2", 0)
		if err != nil {
			return w, err
		}
		pc21, err := optionalCardFloat(h, "PC2_1", 0)
		if err != nil {
			return w, err
		}
		pc22, err := optionalCardFloat(h, "PC2_2", 1)
		if err != nil {
			return w, err
		}
		// Legacy CROTA2 is supported when no PC matrix was specified.
		if _, hasPC := h["PC1_1"]; !hasPC {
			if rot, ok := h["CROTA2"]; ok && rot != "" {
				deg, err := cardFloat(h, "CROTA2")
				if err != nil {
					return w, err
				}
				theta := deg * math.Pi / 180
				pc11, pc12, pc21, pc22 = math.Cos(theta), -math.Sin(theta)*sy/sx, math.Sin(theta)*sx/sy, math.Cos(theta)
			}
		}
		w.cd = [2][2]float64{{sx * pc11, sx * pc12}, {sy * pc21, sy * pc22}}
	}
	det := w.cd[0][0]*w.cd[1][1] - w.cd[0][1]*w.cd[1][0]
	if math.Abs(det) < 1e-25 {
		return w, errors.New("singular FITS WCS transform")
	}
	w.inv = [2][2]float64{{w.cd[1][1] / det, -w.cd[0][1] / det}, {-w.cd[1][0] / det, w.cd[0][0] / det}}
	if w.a, err = sipTerms(h, "A"); err != nil {
		return w, err
	}
	if w.b, err = sipTerms(h, "B"); err != nil {
		return w, err
	}
	return w, nil
}

// pixelToWorld returns celestial longitude and latitude in radians.
func (w tangentWCS) pixelToWorld(x, y float64) (float64, float64, bool) {
	u, v := x+1-w.crpixX, y+1-w.crpixY
	du, dv := u+polynomial(w.a, u, v), v+polynomial(w.b, u, v)
	xi := (w.cd[0][0]*du + w.cd[0][1]*dv) * math.Pi / 180
	eta := (w.cd[1][0]*du + w.cd[1][1]*dv) * math.Pi / 180
	den := math.Cos(w.dec0) - eta*math.Sin(w.dec0)
	ra := w.ra0 + math.Atan2(xi, den)
	dec := math.Atan2(math.Sin(w.dec0)+eta*math.Cos(w.dec0), math.Hypot(den, xi))
	return ra, dec, !math.IsNaN(ra) && !math.IsNaN(dec) && !math.IsInf(ra, 0) && !math.IsInf(dec, 0)
}
func (w tangentWCS) worldToPixel(ra, dec float64) (float64, float64, bool) {
	dra := math.Remainder(ra-w.ra0, 2*math.Pi)
	sd, cd := math.Sin(dec), math.Cos(dec)
	sd0, cd0 := math.Sin(w.dec0), math.Cos(w.dec0)
	cosc := sd0*sd + cd0*cd*math.Cos(dra)
	if cosc <= 1e-12 {
		return 0, 0, false
	}
	xi := cd * math.Sin(dra) / cosc * 180 / math.Pi
	eta := (cd0*sd - sd0*cd*math.Cos(dra)) / cosc * 180 / math.Pi
	ud := w.inv[0][0]*xi + w.inv[0][1]*eta
	vd := w.inv[1][0]*xi + w.inv[1][1]*eta
	u, v := ud, vd
	for k := 0; k < 30 && (len(w.a) > 0 || len(w.b) > 0); k++ {
		u2, v2 := ud-polynomial(w.a, u, v), vd-polynomial(w.b, u, v)
		if math.IsNaN(u2) || math.IsNaN(v2) || math.IsInf(u2, 0) || math.IsInf(v2, 0) || math.Abs(u2) > 1e6 || math.Abs(v2) > 1e6 {
			return 0, 0, false
		}
		if math.Hypot(u2-u, v2-v) < 1e-6 {
			u, v = u2, v2
			break
		}
		u, v = u2, v2
	}
	if math.Abs(u+polynomial(w.a, u, v)-ud) > 1e-3 || math.Abs(v+polynomial(w.b, u, v)-vd) > 1e-3 {
		return 0, 0, false
	}
	x, y := u+w.crpixX-1, v+w.crpixY-1
	return x, y, !math.IsNaN(x) && !math.IsNaN(y) && !math.IsInf(x, 0) && !math.IsInf(y, 0)
}

func resampleBilinear(b Band, x, y float64, zeroMasked bool) (float64, bool) {
	if x < 0 || y < 0 || x > float64(b.Width-1) || y > float64(b.Height-1) {
		return 0, false
	}
	x0, y0 := int(math.Floor(x)), int(math.Floor(y))
	x1, y1 := x0+1, y0+1
	if x1 >= b.Width {
		x1 = x0
	}
	if y1 >= b.Height {
		y1 = y0
	}
	tx, ty := x-float64(x0), y-float64(y0)
	samples := [4]struct {
		i      int
		weight float64
	}{
		{y0*b.Width + x0, (1 - tx) * (1 - ty)},
		{y0*b.Width + x1, tx * (1 - ty)},
		{y1*b.Width + x0, (1 - tx) * ty},
		{y1*b.Width + x1, tx * ty},
	}
	out := 0.0
	for _, v := range samples {
		if v.weight < 1e-12 {
			continue
		}
		z := b.Pixels[v.i]
		if math.IsNaN(z) || math.IsInf(z, 0) || (zeroMasked && z == 0) {
			return 0, false
		}
		out += z * v.weight
	}
	return out, true
}

func hasZeroPadding(b Band) bool {
	zeros, finite := 0, 0
	for _, v := range b.Pixels {
		if !math.IsNaN(v) && !math.IsInf(v, 0) {
			finite++
			if v == 0 {
				zeros++
			}
		}
	}
	return finite > 0 && float64(zeros)/float64(finite) > 0.05
}

func alignByWCS(loaded []loadedBand, reference string) ([]loadedBand, []skippedFilter, reprojectionReport, error) {
	var report reprojectionReport
	report.Coverage = map[string]float64{}
	report.Method = "TAN/TAN-SIP ICRS bilinear reprojection; common reference grid; no PSF homogenization"
	if len(loaded) == 0 {
		return nil, nil, report, errors.New("no FITS loaded")
	}
	// F770W is a useful mid-band reference when available. Explicit choice wins.
	target := strings.ToUpper(strings.TrimSpace(reference))
	if target == "" {
		target = "F770W"
	}
	refIdx := -1
	for i, b := range loaded {
		if b.choice.Filter == target {
			refIdx = i
			break
		}
	}
	if refIdx < 0 && reference != "" {
		return nil, nil, report, fmt.Errorf("reference filter %s not found", target)
	}
	if refIdx < 0 {
		refIdx = 0
	}
	ref := loaded[refIdx]
	refWCS, err := parseTangentWCS(ref.wcs)
	if err != nil {
		return nil, nil, report, fmt.Errorf("reference filter %s WCS: %w", ref.choice.Filter, err)
	}
	report.Reference = ref.choice.Filter
	report.ReferenceGrid = fmt.Sprintf("%dx%d", ref.band.Width, ref.band.Height)
	validRef := make([]bool, len(ref.band.Pixels))
	refZero := hasZeroPadding(ref.band)
	for i, v := range ref.band.Pixels {
		validRef[i] = !math.IsNaN(v) && !math.IsInf(v, 0) && !(refZero && v == 0)
	}
	validCount := 0
	for _, ok := range validRef {
		if ok {
			validCount++
		}
	}
	if validCount == 0 {
		return nil, nil, report, errors.New("reference image has no valid pixels")
	}
	out := []loadedBand{ref}
	report.Coverage[ref.choice.Filter] = 1
	var skipped []skippedFilter
	for i, src := range loaded {
		if i == refIdx {
			continue
		}
		w, err := parseTangentWCS(src.wcs)
		if err != nil {
			skipped = append(skipped, skippedFilter{src.choice.Filter, "WCS: " + err.Error()})
			continue
		}
		if ok, _ := samePixelGrid(ref.wcs, src.wcs); ok && src.band.Width == ref.band.Width && src.band.Height == ref.band.Height {
			out = append(out, src)
			report.Coverage[src.choice.Filter] = 1
			continue
		}
		pix := make([]float64, len(ref.band.Pixels))
		for j := range pix {
			pix[j] = math.NaN()
		}
		zeroMask := hasZeroPadding(src.band)
		hits := 0
		for y := 0; y < ref.band.Height; y++ {
			for x := 0; x < ref.band.Width; x++ {
				i := y*ref.band.Width + x
				if !validRef[i] {
					continue
				}
				ra, dec, ok := refWCS.pixelToWorld(float64(x), float64(y))
				if !ok {
					continue
				}
				sx, sy, ok := w.worldToPixel(ra, dec)
				if !ok {
					continue
				}
				v, ok := resampleBilinear(src.band, sx, sy, zeroMask)
				if !ok {
					continue
				}
				pix[i] = v
				hits++
			}
		}
		coverage := float64(hits) / float64(validCount)
		report.Coverage[src.choice.Filter] = coverage
		if coverage < 0.05 {
			skipped = append(skipped, skippedFilter{src.choice.Filter, fmt.Sprintf("WCS overlap %.1f%% below required 5%%", 100*coverage)})
			continue
		}
		src.band.Width, src.band.Height = ref.band.Width, ref.band.Height
		src.band.Pixels = pix
		out = append(out, src)
	}
	return out, skipped, report, nil
}
