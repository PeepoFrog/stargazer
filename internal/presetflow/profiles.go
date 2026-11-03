package presetflow

import (
	"fmt"
	"math"
	"strings"

	"github.com/PeepFrog/datastsciparser/internal/renderflow"
)

// ProfileInfo describes an available, versioned rendering profile.
type ProfileInfo struct {
	Name        string
	Description string
}

var availableProfiles = []ProfileInfo{
	{Name: "jwst_natural_v1", Description: "Gentle stretch, no automatic color balancing"},
	{Name: "jwst_balanced_v1", Description: "Auto white balance and moderate green suppression"},
	{Name: "jwst_deep_v1", Description: "Strong log stretch to reveal faint details"},
	{Name: "jwst_auto_v1", Description: "Adaptive FITS bounds and auto tone with white balance"},
	{Name: "jwst_auto_bg_v1", Description: "Adaptive stretch, AutoWB, and optional-background sampling enabled"},
	{Name: "jwst_auto_stars_v1", Description: "Auto stretch and white balance with compact-source color preservation, no background correction"},
	{Name: "jwst_auto_contrast_v1", Description: "Auto stretch, white balance, deeper blacks and stronger shadow contrast"},
	{Name: "jwst_auto_destripe_v1", Description: "Auto stretch, neutral color, robust detector-column destriping and moderate shadow contrast"},
	{Name: "jwst_auto_rowcol_v1", Description: "Auto stretch, destriping and conservative broad column-background correction"},
	{Name: "jwst_auto_denoise_v1", Description: "Auto stretch, conservative destriping, RGB denoising and star-edge protection"},
}

// Profiles returns a copy of the supported profile catalog.
func Profiles() []ProfileInfo {
	return append([]ProfileInfo(nil), availableProfiles...)
}

// Lookup resolves a named profile to concrete rendering settings.
func Lookup(name string) (renderflow.Preset, error) {
	switch strings.TrimSpace(name) {
	case "jwst_natural_v1":
		return renderflow.Preset{
			Name: "jwst_natural_v1", Mode: "sqrt",
			RLow: 0.20, RHigh: 99.7, RGain: 1.00,
			GLow: 0.30, GHigh: 99.3, GGain: 1.00,
			BLow: 0.20, BHigh: 99.7, BGain: 1.00,
			AutoWB: false, GreenSuppress: 0.0, SaveStats: true, StarStrength: 0.85,
		}, nil
	case "jwst_balanced_v1":
		return renderflow.Preset{
			Name: "jwst_balanced_v1", Mode: "sqrt",
			RLow: 0.20, RHigh: 99.7, RGain: 1.00,
			GLow: 0.30, GHigh: 99.3, GGain: 1.00,
			BLow: 0.20, BHigh: 99.7, BGain: 1.00,
			AutoWB: true, GreenSuppress: 0.35, SaveStats: true, StarStrength: 0.85,
		}, nil
	case "jwst_deep_v1":
		return renderflow.Preset{
			Name: "jwst_deep_v1", Mode: "log",
			RLow: 0.10, RHigh: 99.85, RGain: 1.00,
			GLow: 0.10, GHigh: 99.85, GGain: 1.00,
			BLow: 0.10, BHigh: 99.85, BGain: 1.00,
			AutoWB: true, GreenSuppress: 0.35, SaveStats: true, StarStrength: 0.85,
		}, nil
	case "jwst_auto_v1":
		return renderflow.Preset{
			Name: "jwst_auto_v1", Mode: "sqrt",
			RLow: 0.20, RHigh: 99.7, RGain: 1.00,
			GLow: 0.30, GHigh: 99.3, GGain: 1.00,
			BLow: 0.20, BHigh: 99.7, BGain: 1.00,
			AutoWB: true, GreenSuppress: 0.35, SaveStats: true, StarStrength: 0.85,
			AutoStretch: true, AutoStretchTarget: 0.40,
		}, nil
	case "jwst_auto_bg_v1":
		return renderflow.Preset{
			Name: "jwst_auto_bg_v1", Mode: "sqrt",
			RLow: 0.20, RHigh: 99.7, RGain: 1.00,
			GLow: 0.30, GHigh: 99.3, GGain: 1.00,
			BLow: 0.20, BHigh: 99.7, BGain: 1.00,
			AutoWB: true, GreenSuppress: 0.35, SaveStats: true, StarStrength: 0.85,
			AutoStretch: true, AutoStretchTarget: 0.40,
			BackgroundNeutralize: true, BackgroundStrength: 0.70,
		}, nil
	case "jwst_auto_contrast_v1":
		return renderflow.Preset{
			Name: "jwst_auto_contrast_v1", Mode: "sqrt",
			RLow: 0.20, RHigh: 99.7, RGain: 1.00,
			GLow: 0.30, GHigh: 99.3, GGain: 1.00,
			BLow: 0.20, BHigh: 99.7, BGain: 1.00,
			AutoWB: true, GreenSuppress: 0.35, SaveStats: true, StarStrength: 0.85,
			AutoStretch: true, AutoStretchTarget: 0.40,
			BlackPoint: 0.06, ShadowContrast: 1.25,
		}, nil
	case "jwst_auto_destripe_v1":
		return renderflow.Preset{
			Name: "jwst_auto_destripe_v1", Mode: "sqrt",
			RLow: 0.20, RHigh: 99.7, RGain: 1,
			GLow: 0.30, GHigh: 99.3, GGain: 1,
			BLow: 0.20, BHigh: 99.7, BGain: 1,
			AutoWB: true, GreenSuppress: 0.35, SaveStats: true,
			AutoStretch: true, AutoStretchTarget: 0.40,
			BlackPoint: 0.04, ShadowContrast: 1.20,
			Destripe: true, DestripeStrength: 0.75, DestripeAxis: "columns", DestripeWindow: 61,
		}, nil
	case "jwst_auto_rowcol_v1":
		return renderflow.Preset{
			Name: "jwst_auto_rowcol_v1", Mode: "sqrt",
			RLow: 0.20, RHigh: 99.7, RGain: 1,
			GLow: 0.30, GHigh: 99.3, GGain: 1,
			BLow: 0.20, BHigh: 99.7, BGain: 1,
			AutoWB: true, GreenSuppress: 0.35, SaveStats: true,
			AutoStretch: true, AutoStretchTarget: 0.40,
			BlackPoint: 0.04, ShadowContrast: 1.20,
			Destripe: true, DestripeStrength: 0.75, DestripeAxis: "columns", DestripeWindow: 61,
			RowColCorrect: true, RowColStrength: 0.60, RowColAxis: "columns", RowColWindow: 101, RowColPercentile: 25,
		}, nil
	case "jwst_auto_denoise_v1":
		return renderflow.Preset{
			Name: "jwst_auto_denoise_v1", Mode: "sqrt",
			RLow: 0.20, RHigh: 99.7, RGain: 1,
			GLow: 0.30, GHigh: 99.3, GGain: 1,
			BLow: 0.20, BHigh: 99.7, BGain: 1,
			AutoWB: true, GreenSuppress: 0.35, SaveStats: true,
			AutoStretch: true, AutoStretchTarget: 0.38,
			BlackPoint: 0.05, ShadowContrast: 1.20,
			Destripe: true, DestripeStrength: 0.75, DestripeAxis: "columns", DestripeWindow: 61,
			Denoise: true, DenoiseStrength: 0.55, DenoiseRadius: 2, DenoiseChroma: 0.85,
		}, nil
	case "jwst_auto_stars_v1":
		return renderflow.Preset{
			Name: "jwst_auto_stars_v1", Mode: "sqrt",
			RLow: 0.20, RHigh: 99.7, RGain: 1.00,
			GLow: 0.30, GHigh: 99.3, GGain: 1.00,
			BLow: 0.20, BHigh: 99.7, BGain: 1.00,
			AutoWB: true, GreenSuppress: 0.35, SaveStats: true,
			AutoStretch: true, AutoStretchTarget: 0.40,
			StarPreserve: true, StarStrength: 0.85,
		}, nil
	default:
		names := make([]string, 0, len(availableProfiles))
		for _, p := range availableProfiles {
			names = append(names, p.Name)
		}
		return renderflow.Preset{}, fmt.Errorf("unknown profile %q (available: %s)", name, strings.Join(names, ", "))
	}
}

// Resolve selects a profile, then applies ONLY explicitly supplied CLI flags.
// With an empty profile, the original CLI behavior is preserved exactly.
func Resolve(profile string, cliPreset renderflow.Preset, explicitlySet map[string]bool) (renderflow.Preset, error) {
	if strings.TrimSpace(profile) == "" {
		return cliPreset, nil
	}

	p, err := Lookup(profile)
	if err != nil {
		return renderflow.Preset{}, err
	}

	if explicitlySet["preset-name"] {
		p.Name = cliPreset.Name
	}
	if explicitlySet["mode"] {
		p.Mode = cliPreset.Mode
	}
	if explicitlySet["r-low"] {
		p.RLow = cliPreset.RLow
	}
	if explicitlySet["r-high"] {
		p.RHigh = cliPreset.RHigh
	}
	if explicitlySet["r-gain"] {
		p.RGain = cliPreset.RGain
	}
	if explicitlySet["g-low"] {
		p.GLow = cliPreset.GLow
	}
	if explicitlySet["g-high"] {
		p.GHigh = cliPreset.GHigh
	}
	if explicitlySet["g-gain"] {
		p.GGain = cliPreset.GGain
	}
	if explicitlySet["b-low"] {
		p.BLow = cliPreset.BLow
	}
	if explicitlySet["b-high"] {
		p.BHigh = cliPreset.BHigh
	}
	if explicitlySet["b-gain"] {
		p.BGain = cliPreset.BGain
	}
	if explicitlySet["auto-wb"] {
		p.AutoWB = cliPreset.AutoWB
	}
	if explicitlySet["green-suppress"] {
		p.GreenSuppress = cliPreset.GreenSuppress
	}
	if explicitlySet["save-stats"] {
		p.SaveStats = cliPreset.SaveStats
	}
	if explicitlySet["auto-stretch"] {
		p.AutoStretch = cliPreset.AutoStretch
	}
	if explicitlySet["auto-stretch-target"] {
		p.AutoStretchTarget = cliPreset.AutoStretchTarget
	}
	if explicitlySet["background-neutralize"] {
		p.BackgroundNeutralize = cliPreset.BackgroundNeutralize
	}
	if explicitlySet["background-strength"] {
		p.BackgroundStrength = cliPreset.BackgroundStrength
	}
	if explicitlySet["star-preserve"] {
		p.StarPreserve = cliPreset.StarPreserve
	}
	if explicitlySet["star-strength"] {
		p.StarStrength = cliPreset.StarStrength
	}
	if explicitlySet["black-point"] {
		p.BlackPoint = cliPreset.BlackPoint
	}
	if explicitlySet["shadow-contrast"] {
		p.ShadowContrast = cliPreset.ShadowContrast
	}
	if explicitlySet["destripe"] {
		p.Destripe = cliPreset.Destripe
	}
	if explicitlySet["destripe-strength"] {
		p.DestripeStrength = cliPreset.DestripeStrength
	}
	if explicitlySet["destripe-axis"] {
		p.DestripeAxis = cliPreset.DestripeAxis
	}
	if explicitlySet["destripe-window"] {
		p.DestripeWindow = cliPreset.DestripeWindow
	}
	if explicitlySet["rowcol-correct"] {
		p.RowColCorrect = cliPreset.RowColCorrect
	}
	if explicitlySet["rowcol-strength"] {
		p.RowColStrength = cliPreset.RowColStrength
	}
	if explicitlySet["rowcol-axis"] {
		p.RowColAxis = cliPreset.RowColAxis
	}
	if explicitlySet["rowcol-window"] {
		p.RowColWindow = cliPreset.RowColWindow
	}
	if explicitlySet["rowcol-percentile"] {
		p.RowColPercentile = cliPreset.RowColPercentile
	}
	if explicitlySet["denoise"] {
		// Enabling the filter on an older profile should work immediately,
		// even though that profile predates the new denoising parameters.
		wasEnabled := p.Denoise
		p.Denoise = cliPreset.Denoise
		if p.Denoise && !wasEnabled {
			if !explicitlySet["denoise-strength"] && p.DenoiseStrength == 0 {
				p.DenoiseStrength = 0.55
			}
			if !explicitlySet["denoise-radius"] && p.DenoiseRadius == 0 {
				p.DenoiseRadius = 2
			}
			if !explicitlySet["denoise-chroma"] && p.DenoiseChroma == 0 {
				p.DenoiseChroma = 0.85
			}
		}
	}
	if explicitlySet["denoise-strength"] {
		p.DenoiseStrength = cliPreset.DenoiseStrength
	}
	if explicitlySet["denoise-radius"] {
		p.DenoiseRadius = cliPreset.DenoiseRadius
	}
	if explicitlySet["denoise-chroma"] {
		p.DenoiseChroma = cliPreset.DenoiseChroma
	}

	if err := validate(p); err != nil {
		return renderflow.Preset{}, fmt.Errorf("profile %q: %w", profile, err)
	}
	return p, nil
}

func validate(p renderflow.Preset) error {
	switch p.Mode {
	case "linear", "sqrt", "log", "asinh":
	default:
		return fmt.Errorf("unsupported stretch mode %q", p.Mode)
	}
	for _, v := range []struct {
		name      string
		low, high float64
	}{
		{"red", p.RLow, p.RHigh}, {"green", p.GLow, p.GHigh}, {"blue", p.BLow, p.BHigh},
	} {
		if math.IsNaN(v.low) || math.IsNaN(v.high) || v.low < 0 || v.high > 100 || v.low >= v.high {
			return fmt.Errorf("invalid %s percentiles: %.4f..%.4f", v.name, v.low, v.high)
		}
	}
	for _, gain := range []float64{p.RGain, p.GGain, p.BGain} {
		if math.IsNaN(gain) || math.IsInf(gain, 0) || gain < 0 {
			return fmt.Errorf("RGB gain must be finite and non-negative")
		}
	}
	if math.IsNaN(p.AutoStretchTarget) || math.IsInf(p.AutoStretchTarget, 0) ||
		(p.AutoStretch && (p.AutoStretchTarget < 0.05 || p.AutoStretchTarget > 0.95)) {
		return fmt.Errorf("auto stretch target must be in [0.05,0.95]")
	}
	if math.IsNaN(p.BackgroundStrength) || math.IsInf(p.BackgroundStrength, 0) || p.BackgroundStrength < 0 || p.BackgroundStrength > 1 {
		return fmt.Errorf("background strength must be in [0,1]")
	}
	if math.IsNaN(p.StarStrength) || math.IsInf(p.StarStrength, 0) || p.StarStrength < 0 || p.StarStrength > 1 {
		return fmt.Errorf("star strength must be in [0,1]")
	}
	if math.IsNaN(p.GreenSuppress) || p.GreenSuppress < 0 || p.GreenSuppress > 1 {
		return fmt.Errorf("green suppression must be in [0,1]")
	}
	if err := renderflow.ValidateBlackPoint(p); err != nil {
		return err
	}
	if err := renderflow.ValidateDestripe(p); err != nil {
		return err
	}
	if err := renderflow.ValidateRowCol(p); err != nil {
		return err
	}
	if err := renderflow.ValidateDenoise(p); err != nil {
		return err
	}
	return nil
}
