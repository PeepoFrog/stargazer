package renderflow

import (
	"fmt"
	"math"
)

// DenoiseStatistics contains measurements of the RGB-domain noise filter.
// It does not claim to recover detector noise estimates from calibrated FITS.
type DenoiseStatistics struct {
	Enabled               bool    `json:"enabled"`
	Applied               bool    `json:"applied"`
	Status                string  `json:"status"`
	Strength              float64 `json:"strength"`
	Chroma                float64 `json:"chroma"`
	Radius                int     `json:"radius"`
	ValidPixels           int     `json:"valid_pixels"`
	AdjustedPixels        int     `json:"adjusted_pixels"`
	ProtectedPixels       int     `json:"protected_point_sources"`
	MeanAbsoluteRGBChange float64 `json:"mean_absolute_rgb_change"`
}

func effectiveDenoiseRadius(radius int) int {
	if radius == 0 {
		return 2
	}
	return radius
}

func ValidateDenoise(p Preset) error {
	if !finite(p.DenoiseStrength) || p.DenoiseStrength < 0 || p.DenoiseStrength > 1 {
		return fmt.Errorf("denoise strength must be in [0,1]")
	}
	if !finite(p.DenoiseChroma) || p.DenoiseChroma < 0 || p.DenoiseChroma > 1 {
		return fmt.Errorf("denoise chroma must be in [0,1]")
	}
	radius := effectiveDenoiseRadius(p.DenoiseRadius)
	if radius < 1 || radius > 3 {
		return fmt.Errorf("denoise radius must be in [1,3]")
	}
	return nil
}

func newDenoiseStatistics(p Preset) DenoiseStatistics {
	status := "disabled"
	if p.Denoise && p.DenoiseStrength == 0 {
		status = "zero_strength"
	} else if p.Denoise {
		status = "pending"
	}
	return DenoiseStatistics{
		Enabled: p.Denoise, Strength: p.DenoiseStrength,
		Chroma: p.DenoiseChroma, Radius: effectiveDenoiseRadius(p.DenoiseRadius), Status: status,
	}
}

func rgbIntensity(rgb [3]float64) float64 {
	// All three false-color channels contribute evenly to the range weights.
	return (rgb[0] + rgb[1] + rgb[2]) / 3
}

// applyDenoiseRGB performs a joint edge-aware spatial filter after tone
// processing. It smooths chroma more strongly than luminance, keeps missing
// mosaic footprints black, and preserves compact bright peaks. Sources are
// never modified. The conservative single pass cannot correct broad stripes.
func applyDenoiseRGB(src [][3]float64, valid []bool, w, h int, p Preset) ([][3]float64, DenoiseStatistics) {
	stats := newDenoiseStatistics(p)
	if !p.Denoise || p.DenoiseStrength == 0 {
		return src, stats
	}
	if w <= 0 || h <= 0 || len(src) != w*h || len(valid) != len(src) {
		stats.Status = "invalid_dimensions"
		return src, stats
	}
	// This standard deviation selects adjacent pixels of similar intensity.
	// Strong boundaries are rejected instead of being smeared.
	const sigmaIntensity = 0.085
	const sigmaSpatial = 1.30
	radius := stats.Radius
	spatial := make([]float64, (2*radius+1)*(2*radius+1))
	for dy := -radius; dy <= radius; dy++ {
		for dx := -radius; dx <= radius; dx++ {
			spatial[(dy+radius)*(2*radius+1)+dx+radius] =
				math.Exp(-float64(dx*dx+dy*dy) / (2 * sigmaSpatial * sigmaSpatial))
		}
	}
	out := make([][3]float64, len(src))
	copy(out, src)
	var absoluteChange float64
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*w + x
			if !valid[i] {
				continue
			}
			stats.ValidPixels++
			center := src[i]
			centerY := rgbIntensity(center)
			// Protect compact point sources: local intensity maxima are often
			// astronomical stars or unresolved galaxies. Only comparable valid
			// 8-neighbors take part in this local-peak test.
			maxNeighbor := -math.MaxFloat64
			neighborCount := 0
			for dy := -1; dy <= 1; dy++ {
				ny := y + dy
				if ny < 0 || ny >= h {
					continue
				}
				for dx := -1; dx <= 1; dx++ {
					nx := x + dx
					if (dx == 0 && dy == 0) || nx < 0 || nx >= w {
						continue
					}
					j := ny*w + nx
					if !valid[j] {
						continue
					}
					neighborCount++
					maxNeighbor = math.Max(maxNeighbor, rgbIntensity(src[j]))
				}
			}
			if neighborCount > 0 && centerY >= 0.12 && centerY-maxNeighbor >= 0.065 {
				stats.ProtectedPixels++
				continue
			}
			var sum [3]float64
			var weights float64
			for dy := -radius; dy <= radius; dy++ {
				ny := y + dy
				if ny < 0 || ny >= h {
					continue
				}
				for dx := -radius; dx <= radius; dx++ {
					nx := x + dx
					if nx < 0 || nx >= w {
						continue
					}
					j := ny*w + nx
					if !valid[j] {
						continue
					}
					dY := rgbIntensity(src[j]) - centerY
					weight := spatial[(dy+radius)*(2*radius+1)+dx+radius] *
						math.Exp(-(dY*dY)/(2*sigmaIntensity*sigmaIntensity))
					weights += weight
					for c := 0; c < 3; c++ {
						sum[c] += weight * src[j][c]
					}
				}
			}
			if weights == 0 {
				continue
			}
			var mean [3]float64
			for c := range mean {
				mean[c] = sum[c] / weights
			}
			meanY := rgbIntensity(mean)
			// Luminance is filtered softly; chroma can be reduced more strongly.
			lumBlend := 0.55 * p.DenoiseStrength
			colorBlend := p.DenoiseStrength * p.DenoiseChroma
			newY := centerY + lumBlend*(meanY-centerY)
			for c := 0; c < 3; c++ {
				oldChroma := center[c] - centerY
				newChroma := mean[c] - meanY
				v := newY + (1-colorBlend)*oldChroma + colorBlend*newChroma
				// Clamp only negative values; existing highlight >1 is retained
				// for accurate clipping statistics at the PNG encoding step.
				out[i][c] = math.Max(0, v)
				absoluteChange += math.Abs(out[i][c] - center[c])
			}
			if out[i] != center {
				stats.AdjustedPixels++
			}
		}
	}
	stats.Status = "applied"
	stats.Applied = true
	if stats.ValidPixels > 0 {
		stats.MeanAbsoluteRGBChange = absoluteChange / (3 * float64(stats.ValidPixels))
	}
	return out, stats
}
