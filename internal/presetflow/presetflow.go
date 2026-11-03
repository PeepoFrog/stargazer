package presetflow

import (
	"github.com/PeepFrog/datastsciparser/internal/cli"
	"github.com/PeepFrog/datastsciparser/internal/renderflow"
)

func Build(opts cli.Options) (renderflow.Preset, error) {
	manual := renderflow.Preset{
		Name:                 opts.PresetName,
		Mode:                 opts.StretchMode,
		RLow:                 opts.RLow,
		RHigh:                opts.RHigh,
		RGain:                opts.RGain,
		GLow:                 opts.GLow,
		GHigh:                opts.GHigh,
		GGain:                opts.GGain,
		BLow:                 opts.BLow,
		BHigh:                opts.BHigh,
		BGain:                opts.BGain,
		AutoWB:               opts.AutoWB,
		GreenSuppress:        opts.GreenSuppress,
		SaveStats:            opts.SaveStats,
		AutoStretch:          opts.AutoStretch,
		AutoStretchTarget:    opts.AutoStretchTarget,
		BackgroundNeutralize: opts.BackgroundNeutralize,
		BackgroundStrength:   opts.BackgroundStrength,
		StarPreserve:         opts.StarPreserve,
		StarStrength:         opts.StarStrength,
		BlackPoint:           opts.BlackPoint,
		ShadowContrast:       opts.ShadowContrast,
		Destripe:             opts.Destripe,
		DestripeStrength:     opts.DestripeStrength,
		DestripeAxis:         opts.DestripeAxis,
		DestripeWindow:       opts.DestripeWindow,
		RowColCorrect:        opts.RowColCorrect,
		RowColStrength:       opts.RowColStrength,
		RowColAxis:           opts.RowColAxis,
		RowColWindow:         opts.RowColWindow,
		RowColPercentile:     opts.RowColPercentile,
		Denoise:              opts.Denoise,
		DenoiseStrength:      opts.DenoiseStrength,
		DenoiseRadius:        opts.DenoiseRadius,
		DenoiseChroma:        opts.DenoiseChroma,
	}
	return Resolve(opts.Profile, manual, opts.ExplicitRenderFlags)
}
