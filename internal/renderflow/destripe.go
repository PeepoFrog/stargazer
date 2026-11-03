package renderflow

import (
	"fmt"
	"math"
	"sort"
)

// Destriping runs on in-memory FITS intensities before percentile estimation.
// The source FITS files are unchanged. It targets additive, detector-aligned
// narrow striping, rather than large-scale background gradients.
// It is deliberately opt-in because real diffuse features can be aligned
// with detector columns/rows too.
type DestripeChannelStatistics struct {
	MeasuredLines    int     `json:"measured_lines"`
	AdjustedLines    int     `json:"adjusted_lines"`
	AdjustedPixels   int     `json:"adjusted_pixels"`
	SampledPixels    int     `json:"sampled_pixels"`
	RMSCorrectionRaw float64 `json:"rms_correction_raw"`
	MaxCorrectionRaw float64 `json:"max_abs_correction_raw"`
}

type DestripeStatistics struct {
	Enabled  bool                                 `json:"enabled"`
	Applied  bool                                 `json:"applied"`
	Status   string                               `json:"status"`
	Axis     string                               `json:"axis"`
	Strength float64                              `json:"strength"`
	Window   int                                  `json:"window"`
	Channels map[string]DestripeChannelStatistics `json:"channels"`
}

const (
	defaultDestripeWindow = 61
	maxDestripeSamples    = 384
	minDestripeWindow     = 7
	maxDestripeWindow     = 201
)

func effectiveDestripeWindow(n int) int {
	if n == 0 {
		return defaultDestripeWindow
	}
	return n
}
func effectiveDestripeAxis(s string) string {
	if s == "" {
		return "columns"
	}
	return s
}

func ValidateDestripe(p Preset) error {
	if !finite(p.DestripeStrength) || p.DestripeStrength < 0 || p.DestripeStrength > 1 {
		return fmt.Errorf("destripe strength must be in [0,1]")
	}
	window := effectiveDestripeWindow(p.DestripeWindow)
	if window < minDestripeWindow || window > maxDestripeWindow || window%2 != 1 {
		return fmt.Errorf("destripe window must be an odd integer in [7,201]")
	}
	switch effectiveDestripeAxis(p.DestripeAxis) {
	case "columns", "rows", "both":
	default:
		return fmt.Errorf("destripe axis must be columns, rows, or both")
	}
	return nil
}

// applyDestripe preserves blank FITS footprints, works independently per
// channel and returns new images without mutating the caller's data.
func applyDestripe(images [3]GrayImage, p Preset) ([3]GrayImage, DestripeStatistics) {
	stats := DestripeStatistics{
		Enabled:  p.Destripe,
		Axis:     effectiveDestripeAxis(p.DestripeAxis),
		Strength: p.DestripeStrength,
		Window:   effectiveDestripeWindow(p.DestripeWindow),
		Status:   "disabled",
		Channels: make(map[string]DestripeChannelStatistics, 3),
	}
	if !p.Destripe || p.DestripeStrength == 0 {
		if p.Destripe {
			stats.Status = "zero_strength"
		}
		return images, stats
	}
	// Keep FITS zero-valued unexposed mosaic footprints untouched.
	n := len(images[0].Pix)
	blank := make([]bool, n)
	for i := range blank {
		blank[i] = blankFootprint(images, i)
	}
	for c, name := range []string{"red", "green", "blue"} {
		src := images[c]
		pix := append([]float64(nil), src.Pix...)
		cs := DestripeChannelStatistics{}
		if stats.Axis == "columns" || stats.Axis == "both" {
			m := destripeOneAxis(pix, src.W, src.H, blank, true, p.DestripeStrength, stats.Window)
			cs = addDestripeChannelStats(cs, m)
		}
		if stats.Axis == "rows" || stats.Axis == "both" {
			m := destripeOneAxis(pix, src.W, src.H, blank, false, p.DestripeStrength, stats.Window)
			cs = addDestripeChannelStats(cs, m)
		}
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
		stats.Channels[name] = cs
	}
	if stats.Applied {
		stats.Status = "applied"
	} else {
		stats.Status = "insufficient_evidence"
	}
	return images, stats
}

func addDestripeChannelStats(a, b DestripeChannelStatistics) DestripeChannelStatistics {
	// RMS is combined as an energy-weighted measure of corrected line offsets.
	energy := a.RMSCorrectionRaw*a.RMSCorrectionRaw*float64(a.AdjustedLines) +
		b.RMSCorrectionRaw*b.RMSCorrectionRaw*float64(b.AdjustedLines)
	a.MeasuredLines += b.MeasuredLines
	a.AdjustedLines += b.AdjustedLines
	a.AdjustedPixels += b.AdjustedPixels
	a.SampledPixels += b.SampledPixels
	a.MaxCorrectionRaw = math.Max(a.MaxCorrectionRaw, b.MaxCorrectionRaw)
	if a.AdjustedLines > 0 {
		a.RMSCorrectionRaw = math.Sqrt(energy / float64(a.AdjustedLines))
	}
	return a
}

// destripeOneAxis extracts high-frequency stripe offsets from multiple
// spatially separated scan lines. Local winsorized moving means suppress
// actual broad sky gradients. Aggregation uses the median along the stripe,
// then a wide median filter removes smooth astrophysical structure.
func destripeOneAxis(
	pix []float64, w, h int, blank []bool, columns bool, strength float64, window int,
) DestripeChannelStatistics {
	var out DestripeChannelStatistics
	lanes, cross := w, h
	if !columns {
		lanes, cross = h, w
	}
	radius := window / 2
	if lanes < window+2 || cross < 16 {
		return out
	}
	// Ignore literal zero only when it is a common footprint sentinel.
	zeroCount := 0
	for i, v := range pix {
		if v == 0 && !blank[i] {
			zeroCount++
		}
	}
	maskZero := zeroCount*20 >= len(pix)
	valid := func(i int) bool {
		return !blank[i] && finite(pix[i]) && (!maskZero || pix[i] != 0)
	}
	// High source intensities are outliers for a detector-bias estimator.
	validVals := make([]float64, 0, len(pix)/8+1)
	step := maxInt(1, len(pix)/16384)
	for i := 0; i < len(pix); i += step {
		if valid(i) {
			validVals = append(validVals, pix[i])
		}
	}
	if len(validVals) < 128 {
		return out
	}
	sort.Float64s(validVals)
	capHigh := percentileFromSorted(validVals, 95)
	low := percentileFromSorted(validVals, 2)
	hi := percentileFromSorted(validVals, 98)
	maxOffset := 0.08 * math.Max(0, hi-low)
	if maxOffset <= 0 {
		return out
	}
	index := func(lane, s int) int {
		if columns {
			return s*w + lane
		}
		return lane*w + s
	}
	buckets := make([][]float64, lanes)
	stride := maxInt(1, (cross+maxDestripeSamples-1)/maxDestripeSamples)
	for s := 0; s < cross; s += stride {
		// Split each scan into contiguous valid mosaic regions, ensuring
		// the local estimate cannot bridge an unexposed FITS gap.
		for start := 0; start < lanes; {
			for start < lanes && !valid(index(start, s)) {
				start++
			}
			if start >= lanes {
				break
			}
			end := start
			for end < lanes && valid(index(end, s)) {
				end++
			}
			if end-start >= window {
				prefix := make([]float64, end-start+1)
				for l := start; l < end; l++ {
					prefix[l-start+1] = prefix[l-start] + math.Min(pix[index(l, s)], capHigh)
				}
				for l := start + radius; l < end-radius; l++ {
					v := pix[index(l, s)]
					if v > capHigh { // protect stars and high-contrast structures
						continue
					}
					left, right := l-radius-start, l+radius+1-start
					background := (prefix[right] - prefix[left]) / float64(window)
					buckets[l] = append(buckets[l], v-background)
					out.SampledPixels++
				}
			}
			start = end
		}
	}
	median := make([]float64, lanes)
	noise := make([]float64, lanes)
	counts := make([]int, lanes)
	minSamples := maxInt(12, minInt(40, (cross+stride-1)/stride/12))
	for l, values := range buckets {
		if len(values) < minSamples {
			continue
		}
		sort.Float64s(values)
		m := percentileFromSorted(values, 50)
		deviation := make([]float64, len(values))
		for j, v := range values {
			deviation[j] = math.Abs(v - m)
		}
		sort.Float64s(deviation)
		median[l] = m
		noise[l] = 1.4826 * percentileFromSorted(deviation, 50)
		counts[l] = len(values)
		out.MeasuredLines++
	}
	if out.MeasuredLines < window {
		return out
	}
	// Remove the slowly varying cross-detector profile. This also avoids
	// subtracting a uniform true sky offset from every column/row.
	offsets := make([]float64, lanes)
	for l := 0; l < lanes; l++ {
		if counts[l] == 0 {
			continue
		}
		nearby := make([]float64, 0, window)
		for k := maxInt(0, l-radius); k <= minInt(lanes-1, l+radius); k++ {
			if counts[k] > 0 {
				nearby = append(nearby, median[k])
			}
		}
		if len(nearby) < radius/2 {
			continue
		}
		sort.Float64s(nearby)
		bias := median[l] - percentileFromSorted(nearby, 50)
		// About 2.5 standard errors of a column estimate: avoid adding
		// detector-pattern noise when there is no coherent stripe.
		threshold := 2.5 * noise[l] / math.Sqrt(float64(counts[l]))
		if math.Abs(bias) <= threshold {
			continue
		}
		offsets[l] = clamp(bias, -maxOffset, maxOffset) * strength
	}
	var sumSq float64
	for l, delta := range offsets {
		if delta == 0 {
			continue
		}
		out.AdjustedLines++
		out.MaxCorrectionRaw = math.Max(out.MaxCorrectionRaw, math.Abs(delta))
		sumSq += delta * delta
		for s := 0; s < cross; s++ {
			i := index(l, s)
			if valid(i) {
				pix[i] -= delta
				out.AdjustedPixels++
			}
		}
	}
	if out.AdjustedLines > 0 {
		out.RMSCorrectionRaw = math.Sqrt(sumSq / float64(out.AdjustedLines))
	}
	return out
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
