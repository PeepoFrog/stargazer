package renderflow

import (
	"math"
	"sort"
)

// StretchBounds are the raw FITS values used to normalize a channel into 0..1.
// Percentiles refer to the pixels included when those bounds were computed.
type StretchBounds struct {
	LowRaw         float64 `json:"low_raw"`
	HighRaw        float64 `json:"high_raw"`
	LowPercentile  float64 `json:"low_percentile"`
	HighPercentile float64 `json:"high_percentile"`
	MaskedZeros    bool    `json:"masked_zeros"`
}

// AutoStretchStatistics makes the automatic exposure decision reproducible.
// Gamma is shared by all RGB channels to minimize hue shifts.
type AutoStretchStatistics struct {
	Enabled             bool                     `json:"enabled"`
	TargetBrightness    float64                  `json:"target_brightness"`
	ReferencePercentile float64                  `json:"reference_percentile"`
	ReferenceBrightness float64                  `json:"reference_brightness"`
	Gamma               float64                  `json:"gamma"`
	Samples             int                      `json:"samples"`
	Bounds              map[string]StretchBounds `json:"bounds"`
}

const (
	autoLowPercentile  = 0.5
	autoHighPercentile = 99.8
	autoReferencePct   = 75.0
	defaultAutoTarget  = 0.40
	maxAutoToneSamples = 16384
	minimumToneGamma   = 0.60
	maximumToneGamma   = 1.60
)

func manualBounds(img GrayImage, low, high float64) StretchBounds {
	bounds := StretchBounds{
		LowRaw: percentileFromSorted(img.Sorted, low), HighRaw: percentileFromSorted(img.Sorted, high),
		LowPercentile: low, HighPercentile: high,
	}
	return ensureBounds(bounds)
}

func autoBounds(img GrayImage) StretchBounds {
	values := img.Sorted // Already sorted by ReadFirst2DImage / cropCenter.
	masked := false
	// Exact zero is a common blank/footprint value in FITS mosaics. Exclude it
	// from quantile estimation only if zero occupies >= 10% of the image.
	if len(values) >= 10 {
		firstZero := sort.SearchFloat64s(values, 0)
		lastZero := sort.Search(len(values), func(i int) bool { return values[i] > 0 })
		if lastZero-firstZero >= len(values)/10 && len(values)-(lastZero-firstZero) > 0 {
			filtered := make([]float64, 0, len(values)-(lastZero-firstZero))
			filtered = append(filtered, values[:firstZero]...)
			filtered = append(filtered, values[lastZero:]...)
			values = filtered
			masked = true
		}
	}
	return ensureBounds(StretchBounds{
		LowRaw: percentileFromSorted(values, autoLowPercentile), HighRaw: percentileFromSorted(values, autoHighPercentile),
		LowPercentile: autoLowPercentile, HighPercentile: autoHighPercentile, MaskedZeros: masked,
	})
}

func ensureBounds(b StretchBounds) StretchBounds {
	margin := math.Max(1e-9, math.Abs(b.LowRaw)*1e-12)
	if b.HighRaw-b.LowRaw <= margin {
		// Interpolating a constant series can introduce ~1 ULP of rounding.
		// Anchor low to the larger endpoint so a flat frame stays black.
		b.LowRaw = math.Max(b.LowRaw, b.HighRaw)
		b.HighRaw = b.LowRaw + margin
	}
	return b
}

func computeStretch(red, green, blue GrayImage, p Preset) AutoStretchStatistics {
	imgs := [3]GrayImage{red, green, blue}
	lows := [3]float64{p.RLow, p.GLow, p.BLow}
	highs := [3]float64{p.RHigh, p.GHigh, p.BHigh}
	stats := AutoStretchStatistics{
		Enabled: p.AutoStretch, Gamma: 1, ReferencePercentile: autoReferencePct,
		Bounds: make(map[string]StretchBounds, 3),
	}
	var bounds [3]StretchBounds
	for c, name := range []string{"red", "green", "blue"} {
		if p.AutoStretch {
			bounds[c] = autoBounds(imgs[c])
		} else {
			bounds[c] = manualBounds(imgs[c], lows[c], highs[c])
		}
		stats.Bounds[name] = bounds[c]
	}
	if !p.AutoStretch {
		return stats
	}
	stats.TargetBrightness = p.AutoStretchTarget
	if stats.TargetBrightness == 0 { // Programmatically constructed presets can omit it.
		stats.TargetBrightness = defaultAutoTarget
	}

	// Estimate a robust, foreground-representative exposure level from up to
	// 16K spatially spread pixels after normalization and the chosen base mode.
	// A shared gamma then moves the 75th percentile toward the target.
	n := len(red.Pix)
	step := (n + maxAutoToneSamples - 1) / maxAutoToneSamples
	if step < 1 {
		step = 1
	}
	brightness := make([]float64, 0, minInt(n, maxAutoToneSamples))
	for i := 0; i < n; i += step {
		channels := [3]float64{red.Pix[i], green.Pix[i], blue.Pix[i]}
		var sum float64
		for c, v := range channels {
			sum += applyStretch(normalize(v, bounds[c].LowRaw, bounds[c].HighRaw), p.Mode)
		}
		v := sum / 3
		// An all-black mosaic footprint must not dominate exposure selection.
		if v > 0.001 && v < 1 && !math.IsNaN(v) {
			brightness = append(brightness, v)
		}
	}
	stats.Samples = len(brightness)
	if len(brightness) > 0 {
		sort.Float64s(brightness)
		stats.ReferenceBrightness = percentileFromSorted(brightness, autoReferencePct)
		if stats.ReferenceBrightness > 0 && stats.ReferenceBrightness < 1 {
			stats.Gamma = clamp(
				math.Log(stats.TargetBrightness)/math.Log(stats.ReferenceBrightness),
				minimumToneGamma, maximumToneGamma,
			)
		}
	}
	return stats
}

func applyAutoTone(v, gamma float64) float64 {
	if gamma == 1 {
		return v
	}
	return math.Pow(clamp01(v), gamma)
}
