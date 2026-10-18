package renderflow

import "math"

// StarPreservationStatistics describes highlight compression applied only to
// compact, bright local maxima. These are heuristic stellar candidates; a
// point-like nebular knot or detector artifact can also meet the criteria.
type StarPreservationStatistics struct {
	Enabled               bool    `json:"enabled"`
	Strength              float64 `json:"strength"`
	DetectedCandidates    int     `json:"detected_candidates"`
	AdjustedPixels        int     `json:"adjusted_pixels"`
	OverRangePixelsBefore int     `json:"over_range_pixels_before"`
	OverRangePixelsAfter  int     `json:"over_range_pixels_after"`
}

const (
	starPeakMinimum = 1.02 // at least one display RGB channel could clip
	starContrast    = 0.70 // annulus mean must be < 70% of the peak
	starMaskRadius  = 2
	starFITSMax     = 6.0 // limit extreme FITS outliers before hue estimation
)

// starMask returns a smooth, two-pixel mask around isolated bright maxima.
// Memory: three float32 arrays (12 bytes/pixel), allocated only when enabled.
func starMask(images [3]GrayImage, bounds [3]StretchBounds, p Preset,
	gamma float64, gains [3]float64, greenSuppress float64,
	bg BackgroundStatistics, offsets [3]float64,
) ([]float32, int) {
	w, h := images[0].W, images[0].H
	if w < 7 || h < 7 {
		return nil, 0
	}
	lum := make([]float32, w*h)
	peak := make([]float32, w*h)
	for i := range lum {
		if blankFootprint(images, i) {
			continue
		}
		rgb := extendedRGBAt(images, bounds, p.Mode, gamma, gains, greenSuppress, bg, offsets, i)
		lum[i] = float32(math.Max(0, (rgb[0]+rgb[1]+rgb[2])/3))
		peak[i] = float32(math.Max(rgb[0], math.Max(rgb[1], rgb[2])))
	}

	mask := make([]float32, w*h)
	centers := 0
	for y := 3; y < h-3; y++ {
		for x := 3; x < w-3; x++ {
			i := y*w + x
			v := float64(lum[i])
			if peak[i] <= starPeakMinimum || v < 0.50 || blankFootprint(images, i) {
				continue
			}
			// Require a unique 3x3 local maximum, with at least two neighboring
			// wing pixels; this rejects some isolated hot pixels.
			localMax, wingCount := true, 0
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if dx == 0 && dy == 0 {
						continue
					}
					j := (y+dy)*w + x + dx
					if lum[j] > lum[i] || (lum[j] == lum[i] && j < i) {
						localMax = false
					}
					if lum[j] > float32(math.Min(0.40, v*0.15)) {
						wingCount++
					}
				}
			}
			if !localMax || wingCount < 2 {
				continue
			}
			// Mean of the border of a 7x7 neighborhood measures the
			// surrounding nebula / sky, outside the compact stellar core.
			var annulus float64
			var n int
			for dy := -3; dy <= 3; dy++ {
				for dx := -3; dx <= 3; dx++ {
					if absInt(dx) != 3 && absInt(dy) != 3 {
						continue
					}
					annulus += float64(lum[(y+dy)*w+x+dx])
					n++
				}
			}
			if annulus/float64(n) >= starContrast*v {
				continue
			}
			centers++
			for dy := -starMaskRadius; dy <= starMaskRadius; dy++ {
				for dx := -starMaskRadius; dx <= starMaskRadius; dx++ {
					d2 := dx*dx + dy*dy
					if d2 > starMaskRadius*starMaskRadius {
						continue
					}
					j := (y+dy)*w + x + dx
					weight := float32(math.Exp(-float64(d2) / 2))
					if weight > mask[j] {
						mask[j] = weight
					}
				}
			}
		}
	}
	return mask, centers
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// extendedRGBAt retains channel values above the FITS percentile high cutoff
// for selected stellar pixels. Global stats/stretch and all unmasked pixels
// use the existing clipped pipeline. Extreme raw FITS values are limited to
// avoid numerical instability and outlier-driven colors.
func extendedRGBAt(images [3]GrayImage, bounds [3]StretchBounds, mode string,
	gamma float64, gains [3]float64, greenSuppress float64,
	bg BackgroundStatistics, offsets [3]float64, i int,
) [3]float64 {
	if blankFootprint(images, i) {
		return [3]float64{}
	}
	var rgb [3]float64
	for c := 0; c < 3; c++ {
		v := images[c].Pix[i]
		if !finite(v) {
			continue
		}
		t := clamp((v-bounds[c].LowRaw)/(bounds[c].HighRaw-bounds[c].LowRaw), 0, starFITSMax)
		if t <= 1 {
			rgb[c] = applyAutoTone(applyStretch(t, mode), gamma) * gains[c]
		} else {
			// Extend the stretch smoothly above 1 rather than clipping
			// each channel independently (which destroys highlight hue).
			rgb[c] = math.Pow(1+stretchSlopeAtOne(mode)*(t-1), gamma) * gains[c]
		}
	}
	if greenSuppress > 0 {
		rgb[1] -= math.Max(0, rgb[1]-(rgb[0]+rgb[2])/2) * greenSuppress
	}
	if bg.Applied {
		if rgb[0] <= 0 && rgb[1] <= 0 && rgb[2] <= 0 {
			return [3]float64{}
		}
		rgb = neutralizeBackground(rgb, offsets)
	}
	return rgb
}

func stretchSlopeAtOne(mode string) float64 {
	switch mode {
	case "sqrt":
		return 0.5
	case "log":
		return 1000 / (1001 * math.Log1p(1000))
	case "asinh":
		return 10 / (math.Sqrt(101) * math.Asinh(10))
	default:
		return 1
	}
}

// compressStellarHighlight scales all channels by the same factor, preserving
// their ratio. 0.85 is the start of a smooth highlight shoulder; only over-1
// pixels are processed, so ordinary stellar wings stay unchanged.
func compressStellarHighlight(rgb [3]float64, weight float64) [3]float64 {
	m := math.Max(rgb[0], math.Max(rgb[1], rgb[2]))
	if m <= 1 || weight <= 0 {
		return rgb
	}
	const shoulder = 0.85
	mapped := shoulder + (1-shoulder)*(1-math.Exp(-(m-shoulder)/(1-shoulder)))
	factor := 1 - weight*(1-mapped/m)
	for c := range rgb {
		rgb[c] *= factor
	}
	return rgb
}
