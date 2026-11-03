package cli

import (
	"flag"
	"fmt"
	"log"
	"strings"
)

type Options struct {
	Source string

	Target     string
	SearchMode string

	RadiusDeg float64
	OutDir    string
	Verbose   bool

	PresetName          string
	StretchMode         string
	Profile             string
	ListProfiles        bool
	ExplicitRenderFlags map[string]bool

	RGain                float64
	GGain                float64
	BGain                float64
	AutoWB               bool
	GreenSuppress        float64
	SaveStats            bool
	AutoStretch          bool
	AutoStretchTarget    float64
	BackgroundNeutralize bool
	BackgroundStrength   float64
	StarPreserve         bool
	StarStrength         float64
	BlackPoint           float64
	ShadowContrast       float64
	Destripe             bool
	DestripeStrength     float64
	DestripeAxis         string
	DestripeWindow       int
	RowColCorrect        bool
	RowColStrength       float64
	RowColAxis           string
	RowColWindow         int
	RowColPercentile     float64
	Denoise              bool
	DenoiseStrength      float64
	DenoiseRadius        int
	DenoiseChroma        float64

	RLow  float64
	RHigh float64
	GLow  float64
	GHigh float64
	BLow  float64
	BHigh float64

	AllowCalFits      bool
	AllowSingleFilter bool
	DebugSelection    bool
}

func MustParseOptions() Options {
	source := flag.String("source", "", "required: jwst or hst")

	target := flag.String("target", "", "object name or target label, e.g. 'NGC 3132'")
	searchMode := flag.String("search-mode", "auto", "search mode: auto, exact, position")

	radiusDeg := flag.Float64("radius", 0.03, "search radius in degrees")
	outDir := flag.String("out", "./cli_output", "output directory")
	verbose := flag.Bool("verbose", false, "verbose HTTP logs")

	profile := flag.String("profile", "", "built-in rendering profile (use -list-profiles to see options)")
	listProfiles := flag.Bool("list-profiles", false, "list rendering profiles and exit")
	presetName := flag.String("preset-name", "default_v1", "preset name written to metadata/output filename")
	stretchMode := flag.String("mode", "sqrt", "stretch mode: linear, sqrt, log, asinh")

	rGain := flag.Float64("r-gain", 1.00, "red channel gain")
	gGain := flag.Float64("g-gain", 1.00, "green channel gain")
	bGain := flag.Float64("b-gain", 1.10, "blue channel gain")
	autoWB := flag.Bool("auto-wb", false, "automatically balance RGB channels")
	greenSuppress := flag.Float64("green-suppress", 0, "green suppression strength (0..1)")
	saveStats := flag.Bool("save-stats", true, "save JSON color statistics next to PNG")
	autoStretch := flag.Bool("auto-stretch", false, "automatically select FITS channel bounds and tone gamma")
	autoStretchTarget := flag.Float64("auto-stretch-target", 0.40, "desired 75th-percentile brightness (0.05..0.95)")
	backgroundNeutralize := flag.Bool("background-neutralize", false, "neutralize RGB cast in the darkest valid background pixels")
	backgroundStrength := flag.Float64("background-strength", 0.70, "background neutralization strength (0..1)")
	starPreserve := flag.Bool("star-preserve", false, "preserve RGB ratios in bright compact sources")
	starStrength := flag.Float64("star-strength", 0.85, "star highlight preservation strength (0..1)")
	blackPoint := flag.Float64("black-point", 0, "normalized black-point threshold (0..0.4)")
	shadowContrast := flag.Float64("shadow-contrast", 1.0, "shadow contrast (0.5..3; 1=neutral)")
	destripe := flag.Bool("destripe", false, "remove narrow detector-aligned striping from FITS data")
	destripeStrength := flag.Float64("destripe-strength", 0.75, "destriping strength (0..1)")
	destripeAxis := flag.String("destripe-axis", "columns", "stripe orientation: columns, rows, both")
	destripeWindow := flag.Int("destripe-window", 61, "odd local background window in pixels (7..201)")
	rowColCorrect := flag.Bool("rowcol-correct", false, "remove broad row/column background bias from FITS")
	rowColStrength := flag.Float64("rowcol-strength", 0.60, "row/column correction strength (0..1)")
	rowColAxis := flag.String("rowcol-axis", "columns", "row/column bias axis: columns, rows, both")
	rowColWindow := flag.Int("rowcol-window", 101, "odd smoothing window in pixels (21..501)")
	rowColPercentile := flag.Float64("rowcol-percentile", 25, "low background quantile (5..45)")
	denoise := flag.Bool("denoise", false, "apply edge-aware RGB denoising after tone corrections")
	denoiseStrength := flag.Float64("denoise-strength", 0.55, "luminance denoising strength (0..1)")
	denoiseRadius := flag.Int("denoise-radius", 2, "spatial radius in pixels (1..3)")
	denoiseChroma := flag.Float64("denoise-chroma", 0.85, "relative chromatic denoising strength (0..1)")

	rLow := flag.Float64("r-low", 0.20, "red lower percentile")
	rHigh := flag.Float64("r-high", 99.7, "red upper percentile")
	gLow := flag.Float64("g-low", 0.30, "green lower percentile")
	gHigh := flag.Float64("g-high", 99.3, "green upper percentile")
	bLow := flag.Float64("b-low", 0.20, "blue lower percentile")
	bHigh := flag.Float64("b-high", 99.7, "blue upper percentile")

	allowCalFits := flag.Bool("allow-cal-fits", true, "allow fallback to _cal.fits when _i2d.fits is unavailable")
	allowSingleFilter := flag.Bool("allow-single-filter", true, "allow fallback render when only one usable filter exists")
	debugSelection := flag.Bool("debug-selection", false, "log selection summary and row skip reasons")

	flag.Parse()

	explicit := make(map[string]bool)
	flag.Visit(func(f *flag.Flag) { explicit[f.Name] = true })

	opts := Options{
		Source: strings.TrimSpace(*source),

		Target:     strings.TrimSpace(*target),
		SearchMode: normalizeSearchMode(*searchMode),

		RadiusDeg: *radiusDeg,
		OutDir:    *outDir,
		Verbose:   *verbose,

		PresetName:          *presetName,
		StretchMode:         *stretchMode,
		Profile:             *profile,
		ListProfiles:        *listProfiles,
		ExplicitRenderFlags: explicit,

		RGain:                *rGain,
		GGain:                *gGain,
		BGain:                *bGain,
		AutoWB:               *autoWB,
		GreenSuppress:        *greenSuppress,
		SaveStats:            *saveStats,
		AutoStretch:          *autoStretch,
		AutoStretchTarget:    *autoStretchTarget,
		BackgroundNeutralize: *backgroundNeutralize,
		BackgroundStrength:   *backgroundStrength,
		StarPreserve:         *starPreserve,
		StarStrength:         *starStrength,
		BlackPoint:           *blackPoint,
		ShadowContrast:       *shadowContrast,
		Destripe:             *destripe,
		DestripeStrength:     *destripeStrength,
		DestripeAxis:         *destripeAxis,
		DestripeWindow:       *destripeWindow,
		RowColCorrect:        *rowColCorrect,
		RowColStrength:       *rowColStrength,
		RowColAxis:           *rowColAxis,
		RowColWindow:         *rowColWindow,
		RowColPercentile:     *rowColPercentile,
		Denoise:              *denoise,
		DenoiseStrength:      *denoiseStrength,
		DenoiseRadius:        *denoiseRadius,
		DenoiseChroma:        *denoiseChroma,

		RLow:  *rLow,
		RHigh: *rHigh,
		GLow:  *gLow,
		GHigh: *gHigh,
		BLow:  *bLow,
		BHigh: *bHigh,

		AllowCalFits:      *allowCalFits,
		AllowSingleFilter: *allowSingleFilter,
		DebugSelection:    *debugSelection,
	}

	validateOrExit(opts)
	return opts
}

func validateOrExit(opts Options) {
	if opts.ListProfiles {
		return
	}
	if opts.Source == "" {
		flag.Usage()
		log.Fatal("please specify -source jwst or -source hst")
	}

	if opts.Target == "" {
		log.Fatal("missing required target: use -target")
	}

	switch opts.SearchMode {
	case "auto", "exact", "position":
	default:
		log.Fatalf("invalid -search-mode %q (expected auto, exact, or position)", opts.SearchMode)
	}
}

func (o Options) SearchInput() string {
	return o.Target
}

func normalizeSearchMode(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" {
		return "auto"
	}
	return v
}

func (o Options) SearchModeLabel() string {
	switch o.SearchMode {
	case "auto":
		return "auto_exact_then_position_merge"
	case "exact":
		return "target_name_exact_only"
	case "position":
		return "resolved_position_only"
	default:
		return fmt.Sprintf("unknown(%s)", o.SearchMode)
	}
}
