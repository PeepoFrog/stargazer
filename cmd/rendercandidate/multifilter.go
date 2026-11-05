package main

import (
	"fmt"
	"strings"

	"github.com/PeepFrog/datastsciparser/internal/multifilter"
	"github.com/PeepFrog/datastsciparser/internal/renderflow"
)

type multiCLIConfig struct {
	Source, Target, OutputDir, ProfileName string
	Mode, Geometry, Reference, Observation string
	Red, Green, Blue                       string
	LuminanceStrength                      float64
	ListFilters                            bool
	Preset                                 renderflow.Preset
	Explicit                               map[string]bool
}

// makeMultiFilterOptions enforces that composite mode does not silently discard
// an existing rendercandidate profile setting. For now, the common engine
// supports gains, AutoWB, stretch, green suppression, black point, and shadows;
// advanced detector and display steps belong to the legacy 3-filter pipeline.
func makeMultiFilterOptions(c multiCLIConfig) (multifilter.Options, error) {
	o := multifilter.DefaultOptions()
	o.Source = c.Source
	o.Target = c.Target
	o.OutputDir = c.OutputDir
	o.Geometry = c.Geometry
	o.ReferenceFilter = strings.ToUpper(strings.TrimSpace(c.Reference))
	o.Observation = c.Observation
	o.ListFilters = c.ListFilters
	o.SaveStats = c.Preset.SaveStats
	o.Mix.Mode = c.Mode
	o.Mix.Stretch = c.Preset.Mode
	o.Mix.Groups = [3][]string{
		multifilter.ParseCSV(c.Red), multifilter.ParseCSV(c.Green), multifilter.ParseCSV(c.Blue),
	}
	o.Mix.LuminanceStrength = c.LuminanceStrength
	if o.Mix.Mode != "grouped" && o.Mix.Mode != "luminance_rgb" {
		return o, fmt.Errorf("-composite-mode must be grouped or luminance_rgb")
	}
	if o.Mix.Stretch != "sqrt" && o.Mix.Stretch != "linear" && o.Mix.Stretch != "asinh" {
		return o, fmt.Errorf("multi-filter stretch %q unsupported; use -mode sqrt, linear or asinh", o.Mix.Stretch)
	}
	if c.Preset.AutoStretch || c.Preset.BackgroundNeutralize || c.Preset.StarPreserve ||
		c.Preset.Destripe || c.Preset.RowColCorrect || c.Preset.Denoise {
		return o, fmt.Errorf("multi-filter mode currently supports grouped/luminance compositing and display color corrections; this profile enables Auto Stretch, background correction, star preservation, destriping, row/column correction or denoising that is not available in the shared multi-filter engine; choose a compatible profile or disable those options explicitly")
	}
	for _, key := range []string{
		"r-low", "r-high", "g-low", "g-high", "b-low", "b-high",
		"auto-stretch-target", "background-strength", "star-strength",
		"destripe-strength", "destripe-axis", "destripe-window",
		"rowcol-strength", "rowcol-axis", "rowcol-window", "rowcol-percentile",
		"denoise-strength", "denoise-radius", "denoise-chroma",
	} {
		if c.Explicit[key] {
			return o, fmt.Errorf("-%s applies only to the legacy three-filter rendering pipeline", key)
		}
	}
	profile := strings.TrimSpace(c.ProfileName) != ""
	if profile || c.Explicit["r-gain"] {
		o.Mix.RGain = c.Preset.RGain
	}
	if profile || c.Explicit["g-gain"] {
		o.Mix.GGain = c.Preset.GGain
	}
	if profile || c.Explicit["b-gain"] {
		o.Mix.BGain = c.Preset.BGain
	}
	if profile || c.Explicit["auto-wb"] {
		o.Mix.AutoWB = c.Preset.AutoWB
	}
	if profile || c.Explicit["black-point"] {
		o.Mix.BlackPoint = c.Preset.BlackPoint
	}
	if profile || c.Explicit["green-suppress"] {
		o.Mix.GreenSuppress = c.Preset.GreenSuppress
	}
	if profile || c.Explicit["shadow-contrast"] {
		o.Mix.ShadowContrast = c.Preset.ShadowContrast
	}
	if c.Explicit["preset-name"] {
		o.Name = c.Preset.Name
	} else if profile {
		o.Name = "multi_" + c.ProfileName + "_" + c.Mode
	} else {
		o.Name = "multi_" + c.Mode + "_v1"
	}
	return o, nil
}
