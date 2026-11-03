package renderflow

import (
	"fmt"
	"math"
	"sort"
)

// Row/column background correction estimates LOW-FREQUENCY additive detector
// bias in raw FITS values. Unlike destriping it deliberately smooths the
// per-line background estimates. Since diffuse astronomical emission can
// resemble detector bias, this correction is opt-in.
type RowColChannelStatistics struct {
	SampledPixels    int     `json:"sampled_pixels"`
	MeasuredLines    int     `json:"measured_lines"`
	AdjustedLines    int     `json:"adjusted_lines"`
	AdjustedPixels   int     `json:"adjusted_pixels"`
	LimitedLines     int     `json:"limited_lines"`
	RMSCorrectionRaw float64 `json:"rms_correction_raw"`
	MaxCorrectionRaw float64 `json:"max_abs_correction_raw"`
}

type RowColStatistics struct {
	Enabled              bool                               `json:"enabled"`
	Applied              bool                               `json:"applied"`
	Status               string                             `json:"status"`
	Axis                 string                             `json:"axis"`
	Strength             float64                            `json:"strength"`
	Window               int                                `json:"window"`
	BackgroundPercentile float64                            `json:"background_percentile"`
	Channels             map[string]RowColChannelStatistics `json:"channels"`
}

const (
	defaultRowColWindow     = 101
	minRowColWindow         = 21
	maxRowColWindow         = 501
	defaultRowColPercentile = 25.0
	maxRowColCrossSamples   = 768
)

func effectiveRowColWindow(n int) int {
	if n == 0 {
		return defaultRowColWindow
	}
	return n
}
func effectiveRowColAxis(s string) string {
	if s == "" {
		return "columns"
	}
	return s
}
func effectiveRowColPercentile(q float64) float64 {
	if q == 0 {
		return defaultRowColPercentile
	}
	return q
}

func ValidateRowCol(p Preset) error {
	if !finite(p.RowColStrength) || p.RowColStrength < 0 || p.RowColStrength > 1 {
		return fmt.Errorf("rowcol strength must be in [0,1]")
	}
	win := effectiveRowColWindow(p.RowColWindow)
	if win < minRowColWindow || win > maxRowColWindow || win%2 == 0 {
		return fmt.Errorf("rowcol window must be an odd integer in [21,501]")
	}
	switch effectiveRowColAxis(p.RowColAxis) {
	case "columns", "rows", "both":
	default:
		return fmt.Errorf("rowcol axis must be columns, rows or both")
	}
	q := effectiveRowColPercentile(p.RowColPercentile)
	if !finite(q) || q < 5 || q > 45 {
		return fmt.Errorf("rowcol background percentile must be in [5,45]")
	}
	return nil
}

func applyRowColumnBackground(images [3]GrayImage, p Preset) ([3]GrayImage, RowColStatistics) {
	stats := RowColStatistics{
		Enabled: p.RowColCorrect, Axis: effectiveRowColAxis(p.RowColAxis),
		Strength: p.RowColStrength, Window: effectiveRowColWindow(p.RowColWindow),
		BackgroundPercentile: effectiveRowColPercentile(p.RowColPercentile),
		Status:               "disabled", Channels: make(map[string]RowColChannelStatistics, 3),
	}
	if !p.RowColCorrect || p.RowColStrength == 0 {
		if p.RowColCorrect {
			stats.Status = "zero_strength"
		}
		return images, stats
	}
	blank := make([]bool, len(images[0].Pix))
	for i := range blank {
		blank[i] = blankFootprint(images, i)
	}
	for c, name := range []string{"red", "green", "blue"} {
		src := images[c]
		pix := append([]float64(nil), src.Pix...)
		var cs RowColChannelStatistics
		if stats.Axis == "columns" || stats.Axis == "both" {
			part := rowColOneAxis(pix, src.W, src.H, blank, true, stats)
			cs = combineRowCol(cs, part)
		}
		if stats.Axis == "rows" || stats.Axis == "both" {
			part := rowColOneAxis(pix, src.W, src.H, blank, false, stats)
			cs = combineRowCol(cs, part)
		}
		stats.Channels[name] = cs
		if cs.AdjustedPixels > 0 {
			sorted := make([]float64, 0, len(pix))
			for _, v := range pix {
				if finite(v) {
					sorted = append(sorted, v)
				}
			}
			sort.Float64s(sorted)
			images[c] = GrayImage{W: src.W, H: src.H, Pix: pix, Sorted: sorted}
			stats.Applied = true
		}
	}
	if stats.Applied {
		stats.Status = "applied"
	} else {
		stats.Status = "insufficient_evidence"
	}
	return images, stats
}

func combineRowCol(a, b RowColChannelStatistics) RowColChannelStatistics {
	energy := a.RMSCorrectionRaw*a.RMSCorrectionRaw*float64(a.AdjustedLines) +
		b.RMSCorrectionRaw*b.RMSCorrectionRaw*float64(b.AdjustedLines)
	a.SampledPixels += b.SampledPixels
	a.MeasuredLines += b.MeasuredLines
	a.AdjustedLines += b.AdjustedLines
	a.AdjustedPixels += b.AdjustedPixels
	a.LimitedLines += b.LimitedLines
	a.MaxCorrectionRaw = math.Max(a.MaxCorrectionRaw, b.MaxCorrectionRaw)
	if a.AdjustedLines > 0 {
		a.RMSCorrectionRaw = math.Sqrt(energy / float64(a.AdjustedLines))
	}
	return a
}

func rowColOneAxis(pix []float64, w, h int, blank []bool, columns bool, params RowColStatistics) RowColChannelStatistics {
	var result RowColChannelStatistics
	lanes, cross := w, h
	if !columns {
		lanes, cross = h, w
	}
	win := params.Window
	if lanes < win+4 || cross < 24 {
		return result
	}
	index := func(lane, across int) int {
		if columns {
			return across*w + lane
		}
		return lane*w + across
	}
	// High-intensity sources must not drive the low-background statistic.
	// Compute a raw-intensity correction cap from a robust scene-wide range.
	sample := make([]float64, 0, 12000)
	stride := maxInt(1, len(pix)/12000)
	for i := 0; i < len(pix); i += stride {
		if !blank[i] && finite(pix[i]) {
			sample = append(sample, pix[i])
		}
	}
	if len(sample) < 128 {
		return result
	}
	sort.Float64s(sample)
	q02, q98 := percentileFromSorted(sample, 2), percentileFromSorted(sample, 98)
	capCorrection := 0.35 * (q98 - q02)
	if capCorrection <= 0 || !finite(capCorrection) {
		return result
	}

	estimates := make([]float64, lanes)
	counts := make([]int, lanes)
	var withinLineNoise []float64
	crossStride := maxInt(1, (cross+maxRowColCrossSamples-1)/maxRowColCrossSamples)
	minCount := maxInt(24, minInt(80, cross/(crossStride*5)))
	for lane := 0; lane < lanes; lane++ {
		samples := make([]float64, 0, (cross+crossStride-1)/crossStride)
		for across := 0; across < cross; across += crossStride {
			i := index(lane, across)
			if blank[i] || !finite(pix[i]) {
				continue
			}
			samples = append(samples, pix[i])
		}
		if len(samples) < minCount {
			continue
		}
		sort.Float64s(samples)
		estimates[lane] = percentileFromSorted(samples, params.BackgroundPercentile)
		counts[lane] = len(samples)
		result.MeasuredLines++
		result.SampledPixels += len(samples)
		withinLineNoise = append(withinLineNoise, (percentileFromSorted(samples, 75)-percentileFromSorted(samples, 25))/1.349)
	}
	if result.MeasuredLines < maxInt(24, lanes/3) {
		return result
	}
	sort.Float64s(withinLineNoise)
	typicalNoise := percentileFromSorted(withinLineNoise, 50)

	// A moving median isolates slow drift and rejects a handful of rows/columns
	// contaminated by galaxies or image-edge artifacts. No extrapolation across
	// large missing-coverage gaps is performed.
	radius := win / 2
	smooth := make([]float64, lanes)
	smoothValid := make([]bool, lanes)
	for lane := 0; lane < lanes; lane++ {
		if counts[lane] == 0 {
			continue
		}
		neighbors := make([]float64, 0, win)
		for k := maxInt(0, lane-radius); k <= minInt(lanes-1, lane+radius); k++ {
			if counts[k] != 0 {
				neighbors = append(neighbors, estimates[k])
			}
		}
		minNearby := maxInt(12, (minInt(lanes-1, lane+radius)-maxInt(0, lane-radius)+1)*2/3)
		if len(neighbors) < minNearby {
			continue
		}
		sort.Float64s(neighbors)
		smooth[lane] = percentileFromSorted(neighbors, 50)
		smoothValid[lane] = true
	}
	allSmooth := make([]float64, 0, lanes)
	for lane := range smooth {
		if smoothValid[lane] {
			allSmooth = append(allSmooth, smooth[lane])
		}
	}
	if len(allSmooth) < maxInt(24, lanes/3) {
		return result
	}
	sort.Float64s(allSmooth)
	center := percentileFromSorted(allSmooth, 50)
	// Avoid changing virtually uniform backgrounds due to statistical noise.
	// Conservative threshold deliberately under-corrects weak gradients.
	significance := 2.5 * typicalNoise / math.Sqrt(float64(maxInt(1, minCount*win/4)))
	significance = math.Max(significance, 1e-12*math.Max(1, math.Abs(center)))
	profileRange := percentileFromSorted(allSmooth, 90) - percentileFromSorted(allSmooth, 10)
	if profileRange <= 2*significance {
		return result
	}

	var energy float64
	for lane, validLine := range smoothValid {
		if !validLine {
			continue
		}
		delta := smooth[lane] - center
		if math.Abs(delta) <= significance {
			continue
		}
		if math.Abs(delta) > capCorrection {
			result.LimitedLines++
		}
		delta = clamp(delta, -capCorrection, capCorrection) * params.Strength
		if delta == 0 {
			continue
		}
		result.AdjustedLines++
		energy += delta * delta
		result.MaxCorrectionRaw = math.Max(result.MaxCorrectionRaw, math.Abs(delta))
		for across := 0; across < cross; across++ {
			i := index(lane, across)
			if !blank[i] && finite(pix[i]) {
				pix[i] -= delta
				result.AdjustedPixels++
			}
		}
	}
	if result.AdjustedLines > 0 {
		result.RMSCorrectionRaw = math.Sqrt(energy / float64(result.AdjustedLines))
	}
	return result
}
