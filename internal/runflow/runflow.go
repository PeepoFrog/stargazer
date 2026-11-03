package runflow

import (
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/PeepFrog/datastsciparser/internal/catalogdb"
	"github.com/PeepFrog/datastsciparser/internal/cli"
	"github.com/PeepFrog/datastsciparser/internal/clients"
	"github.com/PeepFrog/datastsciparser/internal/downloader"
	"github.com/PeepFrog/datastsciparser/internal/mastapi"
	"github.com/PeepFrog/datastsciparser/internal/materialize"
	"github.com/PeepFrog/datastsciparser/internal/metadataflow"
	"github.com/PeepFrog/datastsciparser/internal/outputlayout"
	"github.com/PeepFrog/datastsciparser/internal/presetflow"
	"github.com/PeepFrog/datastsciparser/internal/renderflow"
	"github.com/PeepFrog/datastsciparser/internal/searchflow"
	"github.com/PeepFrog/datastsciparser/internal/selectionengine"
	"github.com/PeepFrog/datastsciparser/rgb_configs"
)

type RunRequest struct {
	Source string
	OutDir string

	TargetName           string
	TargetClassification string
	ObservationID        string
	ObservationKey       string

	Preset   renderflow.Preset
	Channels map[string]materialize.ChannelChoice
}

type Result struct {
	Request       RunRequest
	SearchResult  searchflow.Result
	BestCandidate selectionengine.GroupCandidate
	Preset        renderflow.Preset
	Materialized  materialize.Result
	Layout        outputlayout.Layout
	Metadata      map[string]any
	SourceConfig  rgb_configs.SourceConfig
	RenderInfo    renderflow.RenderInfo
}

func DefaultPreset() renderflow.Preset {
	return renderflow.Preset{
		Name:                 "default_v1",
		Mode:                 "sqrt",
		RLow:                 0.20,
		RHigh:                99.7,
		RGain:                1.00,
		GLow:                 0.30,
		GHigh:                99.3,
		GGain:                1.00,
		BLow:                 0.20,
		BHigh:                99.7,
		BGain:                1.10,
		AutoWB:               true,
		GreenSuppress:        0.35,
		SaveStats:            true,
		AutoStretch:          false,
		AutoStretchTarget:    0.40,
		BackgroundNeutralize: false,
		BackgroundStrength:   0.70,
		BlackPoint:           0,
		ShadowContrast:       1,
		Destripe:             false,
		DestripeStrength:     0.75,
		DestripeAxis:         "columns",
		DestripeWindow:       61,
		RowColCorrect:        false,
		RowColStrength:       0.60,
		RowColAxis:           "columns",
		RowColWindow:         101,
		RowColPercentile:     25,
		Denoise:              false,
		DenoiseStrength:      0.55,
		DenoiseRadius:        2,
		DenoiseChroma:        0.85,
	}
}

func BuildRequestFromCatalogCandidate(
	source string,
	rec catalogdb.CandidateRecord,
	outDir string,
	preset renderflow.Preset,
) (RunRequest, error) {
	if preset.Name == "" {
		preset = DefaultPreset()
	}

	req := RunRequest{
		Source:               strings.ToLower(strings.TrimSpace(source)),
		OutDir:               strings.TrimSpace(outDir),
		TargetName:           strings.TrimSpace(rec.TargetName),
		TargetClassification: strings.TrimSpace(rec.TargetClassification),
		ObservationID:        strings.TrimSpace(rec.ObservationID),
		ObservationKey:       strings.TrimSpace(rec.ObservationKey),
		Preset:               preset,
		Channels: map[string]materialize.ChannelChoice{
			"red": {
				RequestedFilter: rec.RedFilter,
				ActualFilter:    rec.RedFilter,
				FallbackRank:    0,
				ProductKind:     rec.ProductKind,
				DataURL:         rec.RedDataURL,
			},
			"green": {
				RequestedFilter: rec.GreenFilter,
				ActualFilter:    rec.GreenFilter,
				FallbackRank:    0,
				ProductKind:     rec.ProductKind,
				DataURL:         rec.GreenDataURL,
			},
			"blue": {
				RequestedFilter: rec.BlueFilter,
				ActualFilter:    rec.BlueFilter,
				FallbackRank:    0,
				ProductKind:     rec.ProductKind,
				DataURL:         rec.BlueDataURL,
			},
		},
	}

	return req, validateRequest(req)
}

func BuildRequestFromSelectedCandidate(
	source string,
	best selectionengine.GroupCandidate,
	outDir string,
	preset renderflow.Preset,
) (RunRequest, error) {
	if preset.Name == "" {
		preset = DefaultPreset()
	}

	req := RunRequest{
		Source:         strings.ToLower(strings.TrimSpace(source)),
		OutDir:         strings.TrimSpace(outDir),
		TargetName:     strings.TrimSpace(best.TargetName),
		ObservationID:  strings.TrimSpace(best.ObservationID),
		ObservationKey: strings.TrimSpace(best.ObservationKey),
		Preset:         preset,
		Channels:       map[string]materialize.ChannelChoice{},
	}

	for _, key := range []string{"red", "green", "blue"} {
		ch, ok := best.Channels[key]
		if !ok {
			return RunRequest{}, fmt.Errorf("missing %s channel in selected candidate", key)
		}
		req.Channels[key] = materialize.ChannelChoice{
			RequestedFilter: ch.RequestedFilter,
			ActualFilter:    ch.ActualFilter,
			FallbackRank:    ch.FallbackRank,
			ProductKind:     ch.ProductKind,
			DataURL:         ch.DataURL,
		}
	}

	return req, validateRequest(req)
}

func RunCandidate(req RunRequest) (Result, error) {
	if err := validateRequest(req); err != nil {
		return Result{}, err
	}

	cfg, err := rgb_configs.GetSourceConfig(req.Source)
	if err != nil {
		return Result{}, fmt.Errorf("get source config: %w", err)
	}

	clientSet := clients.New()
	layout := outputlayout.Build(req.OutDir, cfg.Name, req.TargetName, req.Preset.Name)

	materialized, err := materialize.MaterializeChannels(
		clientSet.Download,
		layout.FitsDir,
		materialize.Candidate{
			TargetName: req.TargetName,
			Channels:   req.Channels,
		},
		materialize.Dependencies{
			FileExists:        fileExists,
			DownloadByDataURI: downloader.DownloadByDataURI,
		},
	)
	if err != nil {
		return Result{}, err
	}

	renderInfo, err := renderflow.RenderAndSave(materialized, req.Preset, layout)
	if err != nil {
		return Result{}, err
	}
	log.Printf("Saved image: %s", layout.ImagePath)
	stats := renderInfo.ColorStats
	if stats.Destripe.Enabled {
		log.Printf("Destriping: status=%s axis=%s strength=%.2f window=%d",
			stats.Destripe.Status, stats.Destripe.Axis, stats.Destripe.Strength, stats.Destripe.Window)
		for _, name := range []string{"red", "green", "blue"} {
			ch := stats.Destripe.Channels[name]
			log.Printf("Destriping %s: measured_lines=%d adjusted_lines=%d pixels=%d rms_raw=%.6g max_raw=%.6g",
				name, ch.MeasuredLines, ch.AdjustedLines, ch.AdjustedPixels, ch.RMSCorrectionRaw, ch.MaxCorrectionRaw)
		}
	}
	if stats.Denoise.Enabled {
		log.Printf("Denoising: status=%s strength=%.2f chroma=%.2f radius=%d adjusted_pixels=%d protected_stars=%d mean_rgb_change=%.5f",
			stats.Denoise.Status, stats.Denoise.Strength, stats.Denoise.Chroma, stats.Denoise.Radius, stats.Denoise.AdjustedPixels, stats.Denoise.ProtectedPixels, stats.Denoise.MeanAbsoluteRGBChange)
	}
	if stats.RowCol.Enabled {
		log.Printf("Background Row/Column: status=%s axis=%s strength=%.2f window=%d percentile=%.1f", stats.RowCol.Status, stats.RowCol.Axis, stats.RowCol.Strength, stats.RowCol.Window, stats.RowCol.BackgroundPercentile)
		for _, name := range []string{"red", "green", "blue"} {
			ch := stats.RowCol.Channels[name]
			log.Printf("Row/Column %s: measured=%d adjusted=%d pixels=%d rms_raw=%.6g max_raw=%.6g", name, ch.MeasuredLines, ch.AdjustedLines, ch.AdjustedPixels, ch.RMSCorrectionRaw, ch.MaxCorrectionRaw)
		}
	}
	if stats.AutoStretch.Enabled {
		log.Printf("Auto Stretch: reference P%.0f=%.4f, target=%.4f, gamma=%.3f, samples=%d",
			stats.AutoStretch.ReferencePercentile, stats.AutoStretch.ReferenceBrightness,
			stats.AutoStretch.TargetBrightness, stats.AutoStretch.Gamma, stats.AutoStretch.Samples)
		for _, channel := range []string{"red", "green", "blue"} {
			bounds := stats.AutoStretch.Bounds[channel]
			log.Printf("Auto Stretch %s: raw FITS low=%.6g high=%.6g (masked zeros=%t)",
				channel, bounds.LowRaw, bounds.HighRaw, bounds.MaskedZeros)
		}
	}
	if stats.Stars.Enabled {
		log.Printf("Star Color Preservation: candidates=%d adjusted_pixels=%d over_range_before=%d after=%d strength=%.2f",
			stats.Stars.DetectedCandidates, stats.Stars.AdjustedPixels, stats.Stars.OverRangePixelsBefore, stats.Stars.OverRangePixelsAfter, stats.Stars.Strength)
	}
	if stats.Background.Enabled {
		log.Printf("Background Neutralization: %s; selected=%d/%d; RGB=(%.3f, %.3f, %.3f); offsets=(%.3f, %.3f, %.3f)",
			stats.Background.Status, stats.Background.SelectedPixels, stats.Background.SampledPixels,
			stats.Background.EstimatedRGB["red"], stats.Background.EstimatedRGB["green"], stats.Background.EstimatedRGB["blue"],
			stats.Background.OffsetsSubtracted["red"], stats.Background.OffsetsSubtracted["green"], stats.Background.OffsetsSubtracted["blue"])
	}
	log.Printf("Color stats means (before -> after, normalized 0..1): R %.3f -> %.3f, G %.3f -> %.3f, B %.3f -> %.3f",
		stats.Before["red"].Mean, stats.After["red"].Mean,
		stats.Before["green"].Mean, stats.After["green"].Mean,
		stats.Before["blue"].Mean, stats.After["blue"].Mean,
	)
	log.Printf("AutoWB gains: R %.3f G %.3f B %.3f; effective gains: R %.3f G %.3f B %.3f",
		stats.AutoWBGains["red"], stats.AutoWBGains["green"], stats.AutoWBGains["blue"],
		stats.EffectiveGains["red"], stats.EffectiveGains["green"], stats.EffectiveGains["blue"],
	)
	log.Printf("High clipping: R %.2f%% G %.2f%% B %.2f%%",
		stats.After["red"].ClippedHighPercent,
		stats.After["green"].ClippedHighPercent,
		stats.After["blue"].ClippedHighPercent,
	)
	if req.Preset.SaveStats {
		if err := metadataflow.WriteJSON(layout.StatsPath, stats); err != nil {
			return Result{}, fmt.Errorf("save color statistics: %w", err)
		}
		log.Printf("Saved color statistics: %s", layout.StatsPath)
	}

	meta := metadataflow.BuildCandidateRun(
		req.Source,
		req.TargetName,
		req.TargetClassification,
		req.ObservationID,
		req.ObservationKey,
		req.Preset,
		materialized,
		layout,
		cfg,
		renderInfo,
	)

	if req.Preset.SaveStats {
		meta["stats_path"] = layout.StatsPath
	}
	if err := metadataflow.WriteJSON(layout.MetadataPath, meta); err != nil {
		return Result{}, err
	}
	log.Printf("Saved metadata: %s", layout.MetadataPath)

	return Result{
		Request:      req,
		Preset:       req.Preset,
		Materialized: materialized,
		Layout:       layout,
		Metadata:     meta,
		SourceConfig: cfg,
		RenderInfo:   renderInfo,
	}, nil
}

func MustRun(opts cli.Options) Result {
	cfg, err := rgb_configs.GetSourceConfig(opts.Source)
	if err != nil {
		panic(err)
	}

	clientSet := clients.New()
	preset, err := presetflow.Build(opts)
	if err != nil {
		panic(err)
	}

	searchResult := searchflow.MustSearch(
		clientSet.Meta,
		cfg,
		opts,
		searchflow.Dependencies{
			ResolveName:             mastapi.ResolveName,
			SearchImagesByPosition:  mastapi.SearchImagesByPosition,
			SearchImagesByExactName: mastapi.SearchImagesByExactTargetName,
			LogTargetRowsSummary:    selectionengine.LogTargetRowsSummary,
		},
	)

	best := selectionengine.MustChooseBest(
		searchResult.Rows,
		searchResult.SearchInput,
		cfg,
		opts.AllowCalFits,
		opts.AllowSingleFilter,
		opts.DebugSelection,
	)

	req, err := BuildRequestFromSelectedCandidate(opts.Source, best, opts.OutDir, preset)
	if err != nil {
		panic(err)
	}

	result, err := RunCandidate(req)
	if err != nil {
		panic(err)
	}

	result.SearchResult = searchResult
	result.BestCandidate = best

	result.Metadata["input_target"] = searchResult.SearchInput
	result.Metadata["canonical_name"] = searchResult.CanonicalName
	result.Metadata["search_mode"] = searchResult.SearchMode
	result.Metadata["search_summary"] = searchResult.Summary
	result.Metadata["selection_mode"] = best.SelectionMode
	result.Metadata["product_kind"] = best.ProductKind
	result.Metadata["winner_candidate"] = map[string]any{
		"target_name":       best.TargetName,
		"observation_id":    best.ObservationID,
		"observation_key":   best.ObservationKey,
		"score":             best.Score,
		"avg_distance":      best.AvgDist,
		"fallback_penalty":  best.FallbackPenalty,
		"duplicate_penalty": best.DuplicatePenalty,
		"selection_mode":    best.SelectionMode,
		"product_kind":      best.ProductKind,
	}

	if err := metadataflow.WriteJSON(result.Layout.MetadataPath, result.Metadata); err != nil {
		panic(err)
	}

	return result
}

func validateRequest(req RunRequest) error {
	if strings.TrimSpace(req.Source) == "" {
		return fmt.Errorf("run request: missing source")
	}
	if strings.TrimSpace(req.TargetName) == "" {
		return fmt.Errorf("run request: missing target name")
	}
	if strings.TrimSpace(req.OutDir) == "" {
		return fmt.Errorf("run request: missing out dir")
	}

	for _, key := range []string{"red", "green", "blue"} {
		ch, ok := req.Channels[key]
		if !ok {
			return fmt.Errorf("run request: missing %s channel", key)
		}
		if strings.TrimSpace(ch.DataURL) == "" {
			return fmt.Errorf("run request: missing dataURL for %s channel", key)
		}
		if strings.TrimSpace(ch.ActualFilter) == "" {
			return fmt.Errorf("run request: missing filter for %s channel", key)
		}
	}

	return nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return !info.IsDir() && info.Size() > 0
}
