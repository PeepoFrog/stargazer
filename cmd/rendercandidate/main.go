package main

import (
	"flag"
	"fmt"
	"log"
	"strings"

	"github.com/PeepFrog/datastsciparser/internal/catalogdb"
	"github.com/PeepFrog/datastsciparser/internal/multifilter"
	"github.com/PeepFrog/datastsciparser/internal/presetflow"
	"github.com/PeepFrog/datastsciparser/internal/renderflow"
	"github.com/PeepFrog/datastsciparser/internal/runflow"
	"github.com/PeepFrog/datastsciparser/internal/userdatapath"
)

func main() {
	var (
		source       = flag.String("source", "jwst", "data source: jwst|hst")
		target       = flag.String("target", "", "exact catalog target name")
		outDir       = flag.String("out", "./cli_output", "output directory")
		profile      = flag.String("profile", "", "built-in rendering profile (use -list-profiles)")
		listProfiles = flag.Bool("list-profiles", false, "list rendering profiles and exit")
		presetName   = flag.String("preset-name", "default_v1", "preset name")
		mode         = flag.String("mode", "sqrt", "stretch mode: linear, sqrt, log, asinh")

		rGain                = flag.Float64("r-gain", 1.00, "red channel gain")
		gGain                = flag.Float64("g-gain", 1.00, "green channel gain")
		bGain                = flag.Float64("b-gain", 1.10, "blue channel gain")
		autoWB               = flag.Bool("auto-wb", false, "automatically balance RGB channels")
		greenSuppress        = flag.Float64("green-suppress", 0, "green suppression strength (0..1)")
		saveStats            = flag.Bool("save-stats", true, "save JSON color statistics next to PNG")
		autoStretch          = flag.Bool("auto-stretch", false, "automatically select channel bounds and tone gamma")
		autoStretchTarget    = flag.Float64("auto-stretch-target", 0.40, "desired 75th-percentile brightness (0.05..0.95)")
		backgroundNeutralize = flag.Bool("background-neutralize", false, "neutralize RGB cast in the darkest valid background pixels")
		backgroundStrength   = flag.Float64("background-strength", 0.70, "background neutralization strength (0..1)")
		starPreserve         = flag.Bool("star-preserve", false, "preserve RGB ratios in bright compact sources")
		starStrength         = flag.Float64("star-strength", 0.85, "star highlight preservation strength (0..1)")
		blackPoint           = flag.Float64("black-point", 0, "normalized black-point threshold (0..0.4)")
		shadowContrast       = flag.Float64("shadow-contrast", 1.0, "shadow contrast (0.5..3; 1=neutral)")
		destripe             = flag.Bool("destripe", false, "remove detector-aligned stripes from FITS")
		destripeStrength     = flag.Float64("destripe-strength", 0.75, "destriping strength (0..1)")
		destripeAxis         = flag.String("destripe-axis", "columns", "stripe orientation: columns, rows, both")
		destripeWindow       = flag.Int("destripe-window", 61, "odd background window (7..201)")
		rowColCorrect        = flag.Bool("rowcol-correct", false, "correct broad background gradients by row or column")
		rowColStrength       = flag.Float64("rowcol-strength", 0.60, "broad background correction strength (0..1)")
		rowColAxis           = flag.String("rowcol-axis", "columns", "background correction axis: columns, rows, both")
		rowColWindow         = flag.Int("rowcol-window", 101, "odd smoothing window in pixels (21..501)")
		rowColPercentile     = flag.Float64("rowcol-percentile", 25, "background percentile (5..45)")
		denoise              = flag.Bool("denoise", false, "reduce spatial and color noise while retaining stars")
		denoiseStrength      = flag.Float64("denoise-strength", 0.55, "luminance denoise strength (0..1)")
		denoiseRadius        = flag.Int("denoise-radius", 2, "denoise neighborhood radius (1..3)")
		denoiseChroma        = flag.Float64("denoise-chroma", 0.85, "relative chroma denoise strength (0..1)")

		multiFilters      = flag.Bool("multi-filters", false, "combine all compatible JWST/MIRI filters into RGB using WCS alignment")
		listFilters       = flag.Bool("list-filters", false, "show all FITS filters for target observation (multi-filter catalog)")
		compositeMode     = flag.String("composite-mode", "grouped", "multi-filter mixing: grouped, luminance_rgb")
		geometry          = flag.String("geometry", "reproject", "multi-filter geometry: reproject, strict, size (unsafe)")
		referenceFilter   = flag.String("reference-filter", "", "multi-filter WCS reference, e.g. F770W")
		observation       = flag.String("observation", "", "multi-filter observation family override")
		redFilters        = flag.String("red-filters", "", "manual red filters comma-separated")
		greenFilters      = flag.String("green-filters", "", "manual green filters comma-separated")
		blueFilters       = flag.String("blue-filters", "", "manual blue filters comma-separated")
		luminanceStrength = flag.Float64("luminance-strength", 0.70, "multi-filter luminance injection (0..1)")

		rLow  = flag.Float64("r-low", 0.20, "red lower percentile")
		rHigh = flag.Float64("r-high", 99.7, "red upper percentile")
		gLow  = flag.Float64("g-low", 0.30, "green lower percentile")
		gHigh = flag.Float64("g-high", 99.3, "green upper percentile")
		bLow  = flag.Float64("b-low", 0.20, "blue lower percentile")
		bHigh = flag.Float64("b-high", 99.7, "blue upper percentile")
	)
	flag.Parse()
	if *listProfiles {
		for _, profile := range presetflow.Profiles() {
			fmt.Printf("%s: %s\n", profile.Name, profile.Description)
		}
		return
	}

	if strings.TrimSpace(*target) == "" {
		log.Fatal("missing required -target")
	}

	// Profile resolution is shared, but multi-filter compositing is opt-in.
	manual := renderflow.Preset{
		Name:                 *presetName,
		Mode:                 *mode,
		RLow:                 *rLow,
		RHigh:                *rHigh,
		RGain:                *rGain,
		GLow:                 *gLow,
		GHigh:                *gHigh,
		GGain:                *gGain,
		BLow:                 *bLow,
		BHigh:                *bHigh,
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
	}

	explicit := make(map[string]bool)
	flag.Visit(func(f *flag.Flag) { explicit[f.Name] = true })
	preset, err := presetflow.Resolve(*profile, manual, explicit)
	if err != nil {
		log.Fatalf("resolve render profile: %v", err)
	}

	if !*multiFilters && !*listFilters {
		for _, name := range []string{"composite-mode", "geometry", "reference-filter", "observation", "red-filters", "green-filters", "blue-filters", "luminance-strength"} {
			if explicit[name] {
				log.Fatalf("-%s requires -multi-filters", name)
			}
		}
	} else {
		multiOpts, err := makeMultiFilterOptions(multiCLIConfig{
			Source: *source, Target: *target, OutputDir: *outDir,
			ProfileName: *profile, Preset: preset, Explicit: explicit,
			Mode: *compositeMode, Geometry: *geometry, Reference: *referenceFilter,
			Observation: *observation,
			Red:         *redFilters, Green: *greenFilters, Blue: *blueFilters,
			LuminanceStrength: *luminanceStrength, ListFilters: *listFilters,
		})
		if err != nil {
			log.Fatalf("multi-filter options: %v", err)
		}
		if err := multifilter.Run(multiOpts); err != nil {
			log.Fatalf("multi-filter render: %v", err)
		}
		return
	}
	log.Printf("Rendering preset=%q mode=%s auto_wb=%t auto_stretch=%t bg=%t destripe=%t rowcol=%t axis=%s strength=%.2f window=%d", preset.Name, preset.Mode, preset.AutoWB, preset.AutoStretch, preset.BackgroundNeutralize, preset.Destripe, preset.RowColCorrect, preset.RowColAxis, preset.RowColStrength, preset.RowColWindow)

	dbPath, err := userdatapath.CatalogDBPath(*source)
	if err != nil {
		log.Fatalf("resolve db path: %v", err)
	}

	store, err := catalogdb.Open(dbPath)
	if err != nil {
		log.Fatalf("open catalog db: %v", err)
	}
	defer store.Close()

	rec, ok, err := store.GetCandidate(*source, *target)
	if err != nil {
		log.Fatalf("get candidate: %v", err)
	}
	if !ok {
		log.Fatalf("candidate not found for source=%q target=%q", *source, *target)
	}

	log.Printf(
		"Candidate debug source=%q target=%q classification=%q obs_id=%q obs_key=%q quality=%q product=%q",
		rec.Source,
		rec.TargetName,
		rec.TargetClassification,
		rec.ObservationID,
		rec.ObservationKey,
		rec.Quality,
		rec.ProductKind,
	)

	log.Printf(
		"Candidate URLs red_filter=%q red_url=%q",
		rec.RedFilter,
		rec.RedDataURL,
	)
	log.Printf(
		"Candidate URLs green_filter=%q green_url=%q",
		rec.GreenFilter,
		rec.GreenDataURL,
	)
	log.Printf(
		"Candidate URLs blue_filter=%q blue_url=%q",
		rec.BlueFilter,
		rec.BlueDataURL,
	)

	req, err := runflow.BuildRequestFromCatalogCandidate(*source, rec, *outDir, preset)
	if err != nil {
		log.Fatalf("build run request: %v", err)
	}

	for _, key := range []string{"red", "green", "blue"} {
		ch := req.Channels[key]
		log.Printf(
			"RunRequest channel=%s requested=%q actual=%q product=%q data_url=%q",
			key,
			ch.RequestedFilter,
			ch.ActualFilter,
			ch.ProductKind,
			ch.DataURL,
		)
	}

	result, err := runflow.RunCandidate(req)
	if err != nil {
		log.Fatalf("run candidate: %v", err)
	}

	log.Printf("Saved image: %s", result.Layout.ImagePath)
	log.Printf("Saved metadata: %s", result.Layout.MetadataPath)
}
