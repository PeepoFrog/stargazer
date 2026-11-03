package renderflow

import (
	"fmt"
	"math"
)

// BlackPointStatistics records the display-domain luminance curve, applied
// after RGB gains, background neutralization and stellar highlight recovery.
// This is an artistic contrast control; it can hide faint diffuse structures.
type BlackPointStatistics struct {
	Enabled         bool    `json:"enabled"`
	BlackPoint      float64 `json:"black_point"`
	ShadowContrast  float64 `json:"shadow_contrast"`
	Pivot           float64 `json:"shadow_pivot"`
	AdjustedPixels  int     `json:"adjusted_pixels"`
	BlackenedPixels int     `json:"blackened_pixels"`
}

const shadowPivot = 0.60

// ValidateBlackPoint is used by both CLI profile resolution and the rendering
// API, so bad values fail consistently even with programmatically built presets.
func ValidateBlackPoint(p Preset) error {
	if !finite(p.BlackPoint) || p.BlackPoint < 0 || p.BlackPoint > 0.4 {
		return fmt.Errorf("black point must be in [0,0.4]")
	}
	if !finite(p.ShadowContrast) || (p.ShadowContrast != 0 && (p.ShadowContrast < 0.5 || p.ShadowContrast > 3)) {
		return fmt.Errorf("shadow contrast must be in [0.5,3] (zero is legacy neutral)")
	}
	return nil
}

// Older programmatically constructed Preset values have no ShadowContrast
// field set, so zero is interpreted as 1 to preserve their output exactly.
func effectiveShadowContrast(v float64) float64 {
	if v == 0 {
		return 1
	}
	return v
}

func newBlackPointStatistics(p Preset) BlackPointStatistics {
	contrast := effectiveShadowContrast(p.ShadowContrast)
	return BlackPointStatistics{
		Enabled:        p.BlackPoint > 0 || contrast != 1,
		BlackPoint:     p.BlackPoint,
		ShadowContrast: contrast,
		Pivot:          shadowPivot,
	}
}

// applyBlackPointRGB applies a luminance-domain curve and scales all three
// channels equally. The curve maps 0->0 and 1->1, and shadow contrast
// operates below 0.60. Values above 1 stay unchanged until PNG encoding.
// Crushed pixels have positive input luminance but output exactly black.
func applyBlackPointRGB(rgb [3]float64, blackPoint, shadowContrast float64) (out [3]float64, crushed, changed bool) {
	if blackPoint == 0 && shadowContrast == 1 {
		return rgb, false, false
	}
	// FITS mosaics may include negative components after sky subtraction;
	// for tone mapping use nonnegative luminance, and preserve original values
	// if there is no positive light to remap.
	lum := (math.Max(0, rgb[0]) + math.Max(0, rgb[1]) + math.Max(0, rgb[2])) / 3
	if lum <= 0 || !finite(lum) {
		return rgb, false, false
	}
	mapped := lum
	if lum <= blackPoint {
		mapped = 0
	} else if lum < 1 && blackPoint > 0 {
		mapped = (lum - blackPoint) / (1 - blackPoint)
	}
	if mapped > 0 && mapped < shadowPivot && shadowContrast != 1 {
		mapped = shadowPivot * math.Pow(mapped/shadowPivot, shadowContrast)
	}
	if mapped == lum {
		return rgb, false, false
	}
	factor := mapped / lum
	for c, v := range rgb {
		out[c] = v * factor
	}
	return out, mapped == 0, true
}
