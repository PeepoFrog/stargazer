package renderflow

import "math"

// ChannelStatistics describes one RGB channel with values on a 0..1 scale.
// AtFullPixels includes both naturally white and clipped-to-white pixels.
// ClippedHighPixels counts values > 1 before the final 8-bit conversion.
type ChannelStatistics struct {
	Min                float64 `json:"min"`
	Max                float64 `json:"max"`
	Mean               float64 `json:"mean"`
	AtZeroPixels       int     `json:"at_zero_pixels"`
	AtZeroPercent      float64 `json:"at_zero_percent"`
	AtFullPixels       int     `json:"at_full_pixels"`
	AtFullPercent      float64 `json:"at_full_percent"`
	ClippedHighPixels  int     `json:"clipped_high_pixels"`
	ClippedHighPercent float64 `json:"clipped_high_percent"`
}

// ColorStatistics records the stages and applied color transformations.
type ColorStatistics struct {
	PixelCount     int                          `json:"pixel_count"`
	Units          string                       `json:"units"`
	BeforeStage    string                       `json:"before_stage"`
	AfterStage     string                       `json:"after_stage"`
	Before         map[string]ChannelStatistics `json:"before"`
	After          map[string]ChannelStatistics `json:"after"`
	ManualGains    map[string]float64           `json:"manual_gains"`
	AutoWBGains    map[string]float64           `json:"auto_wb_gains"`
	EffectiveGains map[string]float64           `json:"effective_gains"`
	AutoWB         bool                         `json:"auto_wb_enabled"`
	GreenSuppress  float64                      `json:"green_suppress"`
	AutoStretch    AutoStretchStatistics        `json:"auto_stretch"`
	Background     BackgroundStatistics         `json:"background_neutralization"`
	Stars          StarPreservationStatistics   `json:"star_preservation"`
	BlackPoint     BlackPointStatistics         `json:"black_point_contrast"`
	Destripe       DestripeStatistics           `json:"destriping"`
	RowCol         RowColStatistics             `json:"background_row_column"`
	Denoise        DenoiseStatistics            `json:"noise_suppression"`
}

type channelAccumulator struct {
	n           int
	min         float64
	max         float64
	sum         float64
	zero        int
	full        int
	clippedHigh int
}

func (a *channelAccumulator) add(value float64, clippedHigh bool) {
	if a.n == 0 {
		a.min, a.max = value, value
	} else {
		a.min = math.Min(a.min, value)
		a.max = math.Max(a.max, value)
	}
	a.sum += value
	a.n++
	if value == 0 {
		a.zero++
	}
	if value >= 1 {
		a.full++
	}
	if clippedHigh {
		a.clippedHigh++
	}
}

func (a *channelAccumulator) result() ChannelStatistics {
	if a.n == 0 {
		return ChannelStatistics{}
	}
	n := float64(a.n)
	return ChannelStatistics{
		Min:                a.min,
		Max:                a.max,
		Mean:               a.sum / n,
		AtZeroPixels:       a.zero,
		AtZeroPercent:      100 * float64(a.zero) / n,
		AtFullPixels:       a.full,
		AtFullPercent:      100 * float64(a.full) / n,
		ClippedHighPixels:  a.clippedHigh,
		ClippedHighPercent: 100 * float64(a.clippedHigh) / n,
	}
}

func rgbMap(v [3]float64) map[string]float64 {
	return map[string]float64{
		"red":   v[0],
		"green": v[1],
		"blue":  v[2],
	}
}
