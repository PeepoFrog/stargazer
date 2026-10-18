package renderflow

import (
	"math"
	"sort"
)

// BackgroundStatistics describes a conservative, global correction in
// normalized display RGB (after AutoWB and green suppression, before 8-bit PNG).
// The measured pixels are the darkest non-blank sampled part of the image.
// Bright nebulae can fill the field, so this heuristic is optional.
type BackgroundStatistics struct {
	Enabled           bool               `json:"enabled"`
	Applied           bool               `json:"applied"`
	Status            string             `json:"status"`
	Strength          float64            `json:"strength"`
	SampledPixels     int                `json:"sampled_pixels"`
	SelectedPixels    int                `json:"selected_pixels"`
	EstimatedRGB      map[string]float64 `json:"estimated_background_rgb"`
	NeutralLevel      float64            `json:"neutral_level"`
	OffsetsSubtracted map[string]float64 `json:"offsets_subtracted"`
}

const (
	maxBackgroundSamples   = 16384
	minBackgroundSamples   = 24
	backgroundDarkFraction = 0.30
	maxBackgroundLevel     = 0.60
	maxBackgroundOffset    = 0.12
)

type backgroundPixel struct {
	rgb        [3]float64
	brightness float64
}

// estimateBackground samples spatially distributed pixels and estimates the
// RGB median of the dimmest 30%. Exactly-zero FITS footprints and black pixels
// are omitted. The subtraction only removes channel-to-channel background
// differences; average background brightness is preserved.
func estimateBackground(
	images [3]GrayImage, bounds [3]StretchBounds, p Preset,
	gamma float64, effective [3]float64, greenSuppress float64,
) (BackgroundStatistics, [3]float64) {
	stats := BackgroundStatistics{
		Enabled:           p.BackgroundNeutralize,
		Strength:          p.BackgroundStrength,
		Status:            "disabled",
		EstimatedRGB:      rgbMap([3]float64{}),
		OffsetsSubtracted: rgbMap([3]float64{}),
	}
	var offsets [3]float64
	if !p.BackgroundNeutralize || p.BackgroundStrength == 0 {
		if p.BackgroundNeutralize {
			stats.Status = "zero_strength"
		}
		return stats, offsets
	}

	n := len(images[0].Pix)
	step := (n + maxBackgroundSamples - 1) / maxBackgroundSamples
	if step < 1 {
		step = 1
	}
	samples := make([]backgroundPixel, 0, minInt(n, maxBackgroundSamples))
	for i := 0; i < n; i += step {
		if blankFootprint(images, i) {
			continue
		}
		_, rgb := transformedRGBAt(images, bounds, p.Mode, gamma, effective, greenSuppress, i)
		brightness := (rgb[0] + rgb[1] + rgb[2]) / 3
		// Ignore clipped black/bright points: neither is a good sky estimator.
		if !finite(brightness) || brightness <= 0.001 || brightness >= maxBackgroundLevel {
			continue
		}
		valid := true
		for _, v := range rgb {
			if !finite(v) {
				valid = false
				break
			}
		}
		if valid {
			samples = append(samples, backgroundPixel{rgb: rgb, brightness: brightness})
		}
	}
	stats.SampledPixels = len(samples)
	if len(samples) < minBackgroundSamples {
		stats.Status = "insufficient_dark_pixels"
		return stats, offsets
	}

	sort.Slice(samples, func(i, j int) bool { return samples[i].brightness < samples[j].brightness })
	count := int(math.Ceil(float64(len(samples)) * backgroundDarkFraction))
	if count < minBackgroundSamples {
		count = minBackgroundSamples
	}
	stats.SelectedPixels = count

	var medians [3]float64
	for c := 0; c < 3; c++ {
		values := make([]float64, count)
		for i := 0; i < count; i++ {
			values[i] = samples[i].rgb[c]
		}
		sort.Float64s(values)
		medians[c] = percentileFromSorted(values, 50)
	}
	stats.EstimatedRGB = rgbMap(medians)
	stats.NeutralLevel = (medians[0] + medians[1] + medians[2]) / 3
	for c := range offsets {
		offsets[c] = clamp(medians[c]-stats.NeutralLevel, -maxBackgroundOffset, maxBackgroundOffset) * p.BackgroundStrength
	}
	stats.OffsetsSubtracted = rgbMap(offsets)
	stats.Applied = math.Abs(offsets[0])+math.Abs(offsets[1])+math.Abs(offsets[2]) > 1e-9
	if stats.Applied {
		stats.Status = "applied"
	} else {
		stats.Status = "already_neutral"
	}
	return stats, offsets
}

func finite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func blankFootprint(images [3]GrayImage, i int) bool {
	return images[0].Pix[i] == 0 && images[1].Pix[i] == 0 && images[2].Pix[i] == 0
}

func transformedRGBAt(
	images [3]GrayImage, bounds [3]StretchBounds, mode string, gamma float64,
	effective [3]float64, greenSuppress float64, i int,
) (before, rgb [3]float64) {
	for c := 0; c < 3; c++ {
		before[c] = applyAutoTone(applyStretch(normalize(images[c].Pix[i], bounds[c].LowRaw, bounds[c].HighRaw), mode), gamma)
		rgb[c] = before[c] * effective[c]
	}
	if greenSuppress > 0 {
		excessGreen := math.Max(0, rgb[1]-(rgb[0]+rgb[2])/2)
		rgb[1] -= excessGreen * greenSuppress
	}
	return before, rgb
}

func neutralizeBackground(rgb [3]float64, offsets [3]float64) [3]float64 {
	for c := range rgb {
		rgb[c] -= offsets[c]
	}
	return rgb
}
