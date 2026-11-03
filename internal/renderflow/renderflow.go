package renderflow

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"sort"

	"codeberg.org/astrogo/fitsio"
	"github.com/PeepFrog/datastsciparser/internal/materialize"
	"github.com/PeepFrog/datastsciparser/internal/outputlayout"
)

type Preset struct {
	Name  string  `json:"name"`
	Mode  string  `json:"mode"`
	RLow  float64 `json:"r_low"`
	RHigh float64 `json:"r_high"`
	RGain float64 `json:"r_gain"`
	GLow  float64 `json:"g_low"`
	GHigh float64 `json:"g_high"`
	GGain float64 `json:"g_gain"`
	BLow  float64 `json:"b_low"`
	BHigh float64 `json:"b_high"`
	BGain float64 `json:"b_gain"`

	AutoWB               bool    `json:"auto_wb"`
	GreenSuppress        float64 `json:"green_suppress"`
	SaveStats            bool    `json:"save_stats"`
	AutoStretch          bool    `json:"auto_stretch"`
	AutoStretchTarget    float64 `json:"auto_stretch_target"`
	BackgroundNeutralize bool    `json:"background_neutralize"`
	BackgroundStrength   float64 `json:"background_strength"`
	StarPreserve         bool    `json:"star_preserve"`
	StarStrength         float64 `json:"star_strength"`
	BlackPoint           float64 `json:"black_point"`
	ShadowContrast       float64 `json:"shadow_contrast"`
	Destripe             bool    `json:"destripe"`
	DestripeStrength     float64 `json:"destripe_strength"`
	DestripeAxis         string  `json:"destripe_axis"`
	DestripeWindow       int     `json:"destripe_window"`
	RowColCorrect        bool    `json:"rowcol_correct"`
	RowColStrength       float64 `json:"rowcol_strength"`
	RowColAxis           string  `json:"rowcol_axis"`
	RowColWindow         int     `json:"rowcol_window"`
	RowColPercentile     float64 `json:"rowcol_percentile"`
	Denoise              bool    `json:"denoise"`
	DenoiseStrength      float64 `json:"denoise_strength"`
	DenoiseRadius        int     `json:"denoise_radius"`
	DenoiseChroma        float64 `json:"denoise_chroma"`
}

type GrayImage struct {
	W      int
	H      int
	Pix    []float64
	Sorted []float64
}

type RenderInfo struct {
	OriginalShapes map[string]string `json:"original_shapes"`
	FinalShape     string            `json:"final_shape"`
	ShapeAdjusted  bool              `json:"shape_adjusted"`
	ColorStats     ColorStatistics   `json:"-"`
}

func readPixelsAsFloat64(img fitsio.Image, n int) ([]float64, error) {
	bitpix := img.Header().Bitpix()

	switch bitpix {
	case 8:
		buf := make([]int8, n)
		if err := img.Read(&buf); err != nil {
			return nil, err
		}
		out := make([]float64, n)
		for i, v := range buf {
			out[i] = float64(uint8(v))
		}
		return out, nil
	case 16:
		buf := make([]int16, n)
		if err := img.Read(&buf); err != nil {
			return nil, err
		}
		out := make([]float64, n)
		for i, v := range buf {
			out[i] = float64(v)
		}
		return out, nil
	case 32:
		buf := make([]int32, n)
		if err := img.Read(&buf); err != nil {
			return nil, err
		}
		out := make([]float64, n)
		for i, v := range buf {
			out[i] = float64(v)
		}
		return out, nil
	case 64:
		buf := make([]int64, n)
		if err := img.Read(&buf); err != nil {
			return nil, err
		}
		out := make([]float64, n)
		for i, v := range buf {
			out[i] = float64(v)
		}
		return out, nil
	case -32:
		buf := make([]float32, n)
		if err := img.Read(&buf); err != nil {
			return nil, err
		}
		out := make([]float64, n)
		for i, v := range buf {
			out[i] = float64(v)
		}
		return out, nil
	case -64:
		buf := make([]float64, n)
		if err := img.Read(&buf); err != nil {
			return nil, err
		}
		return buf, nil
	default:
		return nil, fmt.Errorf("unsupported BITPIX=%d", bitpix)
	}
}

func ReadFirst2DImage(path string) (GrayImage, error) {
	fh, err := os.Open(path)
	if err != nil {
		return GrayImage{}, err
	}
	defer fh.Close()

	f, err := fitsio.Open(fh)
	if err != nil {
		return GrayImage{}, err
	}
	defer f.Close()

	for _, hdu := range f.HDUs() {
		img, ok := hdu.(fitsio.Image)
		if !ok {
			continue
		}

		axes := img.Header().Axes()
		if len(axes) != 2 {
			continue
		}
		if axes[0] <= 0 || axes[1] <= 0 {
			continue
		}

		w, h := axes[0], axes[1]
		n := w * h

		pix, err := readPixelsAsFloat64(img, n)
		if err != nil {
			return GrayImage{}, fmt.Errorf("%s: %w", path, err)
		}

		sortedVals := make([]float64, 0, len(pix))
		for _, v := range pix {
			if !math.IsNaN(v) && !math.IsInf(v, 0) {
				sortedVals = append(sortedVals, v)
			}
		}
		if len(sortedVals) == 0 {
			return GrayImage{}, errors.New("no finite pixels")
		}
		sort.Float64s(sortedVals)

		return GrayImage{
			W:      w,
			H:      h,
			Pix:    pix,
			Sorted: sortedVals,
		}, nil
	}

	return GrayImage{}, errors.New("no 2D image HDU found")
}

func RenderAndSave(
	materialized materialize.Result,
	preset Preset,
	layout outputlayout.Layout,
) (RenderInfo, error) {
	redImg, err := ReadFirst2DImage(materialized.Files["red"])
	if err != nil {
		return RenderInfo{}, fmt.Errorf("read red fits: %w", err)
	}

	greenImg, err := ReadFirst2DImage(materialized.Files["green"])
	if err != nil {
		return RenderInfo{}, fmt.Errorf("read green fits: %w", err)
	}

	blueImg, err := ReadFirst2DImage(materialized.Files["blue"])
	if err != nil {
		return RenderInfo{}, fmt.Errorf("read blue fits: %w", err)
	}

	info := RenderInfo{
		OriginalShapes: map[string]string{
			"red":   fmt.Sprintf("%dx%d", redImg.W, redImg.H),
			"green": fmt.Sprintf("%dx%d", greenImg.W, greenImg.H),
			"blue":  fmt.Sprintf("%dx%d", blueImg.W, blueImg.H),
		},
	}

	var adjusted bool
	redImg, greenImg, blueImg, adjusted = harmonizeToCommonShape(redImg, greenImg, blueImg)
	info.ShapeAdjusted = adjusted
	info.FinalShape = fmt.Sprintf("%dx%d", redImg.W, redImg.H)

	if err := os.MkdirAll(layout.RenderDir, 0o755); err != nil {
		return RenderInfo{}, fmt.Errorf("mkdir render dir: %w", err)
	}

	img, stats, err := RenderPresetWithStats(redImg, greenImg, blueImg, preset)
	if err != nil {
		return RenderInfo{}, fmt.Errorf("render preset: %w", err)
	}
	info.ColorStats = stats

	if err := SavePNG(layout.ImagePath, img); err != nil {
		return RenderInfo{}, fmt.Errorf("save png: %w", err)
	}

	return info, nil
}

func MustRenderAndSave(
	materialized materialize.Result,
	preset Preset,
	layout outputlayout.Layout,
) {
	if _, err := RenderAndSave(materialized, preset, layout); err != nil {
		log.Fatal(err)
	}
}

func harmonizeToCommonShape(red, green, blue GrayImage) (GrayImage, GrayImage, GrayImage, bool) {
	if red.W == green.W && red.H == green.H && red.W == blue.W && red.H == blue.H {
		return red, green, blue, false
	}

	minW := minInt(red.W, minInt(green.W, blue.W))
	minH := minInt(red.H, minInt(green.H, blue.H))

	red = cropCenter(red, minW, minH)
	green = cropCenter(green, minW, minH)
	blue = cropCenter(blue, minW, minH)

	return red, green, blue, true
}

func cropCenter(src GrayImage, targetW, targetH int) GrayImage {
	if src.W == targetW && src.H == targetH {
		return src
	}

	startX := 0
	startY := 0
	if src.W > targetW {
		startX = (src.W - targetW) / 2
	}
	if src.H > targetH {
		startY = (src.H - targetH) / 2
	}

	outPix := make([]float64, 0, targetW*targetH)
	for y := 0; y < targetH; y++ {
		srcY := startY + y
		rowStart := srcY*src.W + startX
		rowEnd := rowStart + targetW
		outPix = append(outPix, src.Pix[rowStart:rowEnd]...)
	}

	sortedVals := make([]float64, 0, len(outPix))
	for _, v := range outPix {
		if !math.IsNaN(v) && !math.IsInf(v, 0) {
			sortedVals = append(sortedVals, v)
		}
	}
	sort.Float64s(sortedVals)

	return GrayImage{
		W:      targetW,
		H:      targetH,
		Pix:    outPix,
		Sorted: sortedVals,
	}
}

func percentileFromSorted(sortedVals []float64, p float64) float64 {
	if len(sortedVals) == 0 {
		return 0
	}
	if p <= 0 {
		return sortedVals[0]
	}
	if p >= 100 {
		return sortedVals[len(sortedVals)-1]
	}

	pos := (p / 100.0) * float64(len(sortedVals)-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	if lo == hi {
		return sortedVals[lo]
	}

	t := pos - float64(lo)
	return sortedVals[lo]*(1-t) + sortedVals[hi]*t
}

// RenderPreset keeps the existing public API for callers that only want an image.
func RenderPreset(red, green, blue GrayImage, p Preset) (*image.RGBA, error) {
	img, _, err := RenderPresetWithStats(red, green, blue, p)
	return img, err
}

// RenderPresetWithStats measures channel values immediately after stretch
// (before gains/color correction) and as they appear in the final 8-bit PNG.
func RenderPresetWithStats(red, green, blue GrayImage, p Preset) (*image.RGBA, ColorStatistics, error) {
	if red.W != green.W || red.W != blue.W || red.H != green.H || red.H != blue.H {
		return nil, ColorStatistics{}, errors.New("shape mismatch")
	}
	if red.W <= 0 || red.H <= 0 || len(red.Pix) != red.W*red.H ||
		len(green.Pix) != len(red.Pix) || len(blue.Pix) != len(red.Pix) {
		return nil, ColorStatistics{}, errors.New("invalid image dimensions or pixel data")
	}
	if !finite(p.BackgroundStrength) || p.BackgroundStrength < 0 || p.BackgroundStrength > 1 {
		return nil, ColorStatistics{}, errors.New("background strength must be in [0,1]")
	}
	if !finite(p.StarStrength) || p.StarStrength < 0 || p.StarStrength > 1 {
		return nil, ColorStatistics{}, errors.New("star strength must be in [0,1]")
	}
	if err := ValidateBlackPoint(p); err != nil {
		return nil, ColorStatistics{}, err
	}
	if err := ValidateDestripe(p); err != nil {
		return nil, ColorStatistics{}, err
	}
	if err := ValidateRowCol(p); err != nil {
		return nil, ColorStatistics{}, err
	}
	if err := ValidateDenoise(p); err != nil {
		return nil, ColorStatistics{}, err
	}
	if p.RGain < 0 || p.GGain < 0 || p.BGain < 0 {
		return nil, ColorStatistics{}, errors.New("RGB gains must be non-negative")
	}
	if p.AutoStretch && (math.IsNaN(p.AutoStretchTarget) || math.IsInf(p.AutoStretchTarget, 0) ||
		(p.AutoStretchTarget != 0 && (p.AutoStretchTarget < 0.05 || p.AutoStretchTarget > 0.95))) {
		return nil, ColorStatistics{}, errors.New("auto stretch target must be in [0.05,0.95]")
	}

	// Correct detector-aligned additive stripes in FITS units, before
	// selecting normalization bounds or calculating automatic color gains.
	images, destripeStats := applyDestripe([3]GrayImage{red, green, blue}, p)
	// Smooth row/column background correction follows high-frequency destriping.
	images, rowColStats := applyRowColumnBackground(images, p)
	red, green, blue = images[0], images[1], images[2]
	stretch := computeStretch(red, green, blue, p)
	rLo, rHi := stretch.Bounds["red"].LowRaw, stretch.Bounds["red"].HighRaw
	gLo, gHi := stretch.Bounds["green"].LowRaw, stretch.Bounds["green"].HighRaw
	bLo, bHi := stretch.Bounds["blue"].LowRaw, stretch.Bounds["blue"].HighRaw

	manual := [3]float64{p.RGain, p.GGain, p.BGain}
	auto := [3]float64{1, 1, 1}
	if p.AutoWB {
		means := [3]float64{
			stretchedMean(red, rLo, rHi, p.Mode, stretch.Gamma),
			stretchedMean(green, gLo, gHi, p.Mode, stretch.Gamma),
			stretchedMean(blue, bLo, bHi, p.Mode, stretch.Gamma),
		}
		target := (means[0] + means[1] + means[2]) / 3
		if target > 0 {
			for c := range auto {
				if means[c] > 0 {
					auto[c] = clamp(target/means[c], 0.5, 2.0)
				}
			}
		}
	}
	effective := [3]float64{
		manual[0] * auto[0],
		manual[1] * auto[1],
		manual[2] * auto[2],
	}
	greenSuppress := clamp(p.GreenSuppress, 0, 1)
	images = [3]GrayImage{red, green, blue}
	bounds := [3]StretchBounds{stretch.Bounds["red"], stretch.Bounds["green"], stretch.Bounds["blue"]}
	backgroundStats, backgroundOffsets := estimateBackground(images, bounds, p, stretch.Gamma, effective, greenSuppress)
	starStats := StarPreservationStatistics{Enabled: p.StarPreserve, Strength: p.StarStrength}
	var stellarMask []float32
	if p.StarPreserve && p.StarStrength > 0 {
		stellarMask, starStats.DetectedCandidates = starMask(images, bounds, p, stretch.Gamma, effective, greenSuppress, backgroundStats, backgroundOffsets)
	}

	stats := ColorStatistics{
		PixelCount:     len(red.Pix),
		Units:          "normalized_0_to_1",
		BeforeStage:    "after_percentile_normalization_and_stretch_before_gains",
		AfterStage:     "final_png_8bit_after_gains_autowb_green_suppression",
		Before:         make(map[string]ChannelStatistics, 3),
		After:          make(map[string]ChannelStatistics, 3),
		ManualGains:    rgbMap(manual),
		AutoWBGains:    rgbMap(auto),
		EffectiveGains: rgbMap(effective),
		AutoWB:         p.AutoWB,
		GreenSuppress:  greenSuppress,
		AutoStretch:    stretch,
		Background:     backgroundStats,
		Stars:          starStats,
		BlackPoint:     newBlackPointStatistics(p),
		Destripe:       destripeStats,
		RowCol:         rowColStats,
		Denoise:        newDenoiseStatistics(p),
	}

	var beforeAcc, afterAcc [3]channelAccumulator
	dst := image.NewRGBA(image.Rect(0, 0, red.W, red.H))
	// Only allocate an extra RGB frame when denoising is enabled. This keeps
	// the legacy path byte-for-byte equivalent to earlier Stargazer releases.
	var pending [][3]float64
	var valid []bool
	if p.Denoise && p.DenoiseStrength > 0 {
		pending = make([][3]float64, len(red.Pix))
		valid = make([]bool, len(red.Pix))
	}
	for y := 0; y < red.H; y++ {
		for x := 0; x < red.W; x++ {
			i := y*red.W + x
			before, rgb := transformedRGBAt(images, bounds, p.Mode, stretch.Gamma, effective, greenSuppress, i)
			for c := range before {
				beforeAcc[c].add(before[c], false)
			}
			if backgroundStats.Applied {
				// Keep black and unexposed FITS mosaic footprints black.
				if blankFootprint(images, i) || (rgb[0] <= 0 && rgb[1] <= 0 && rgb[2] <= 0) {
					rgb = [3]float64{}
				} else {
					rgb = neutralizeBackground(rgb, backgroundOffsets)
				}
			}

			if stellarMask != nil && stellarMask[i] > 0 {
				extended := extendedRGBAt(images, bounds, p.Mode, stretch.Gamma, effective, greenSuppress, backgroundStats, backgroundOffsets, i)
				if math.Max(extended[0], math.Max(extended[1], extended[2])) > 1 {
					stats.Stars.OverRangePixelsBefore++
					corrected := compressStellarHighlight(extended, float64(stellarMask[i])*p.StarStrength)
					if corrected != rgb {
						stats.Stars.AdjustedPixels++
					}
					rgb = corrected
					if math.Max(rgb[0], math.Max(rgb[1], rgb[2])) > 1 {
						stats.Stars.OverRangePixelsAfter++
					}
				}
			}

			// Keep channel ratios stable while adjusting the black point and shadows.
			// This runs after background correction and star highlight preservation.
			rgb, crushed, changed := applyBlackPointRGB(rgb, p.BlackPoint, stats.BlackPoint.ShadowContrast)
			if changed {
				stats.BlackPoint.AdjustedPixels++
			}
			if crushed {
				stats.BlackPoint.BlackenedPixels++
			}

			if pending != nil {
				pending[i] = rgb
				valid[i] = !blankFootprint(images, i) && (rgb[0] != 0 || rgb[1] != 0 || rgb[2] != 0)
				continue
			}
			// Legacy output when denoising is disabled (or strength == 0).
			px := [3]uint8{toByte(rgb[0]), toByte(rgb[1]), toByte(rgb[2])}
			for c := range px {
				afterAcc[c].add(float64(px[c])/255.0, rgb[c] > 1)
			}
			dst.SetRGBA(x, y, color.RGBA{R: px[0], G: px[1], B: px[2], A: 255})
		}
	}
	if pending != nil {
		pending, stats.Denoise = applyDenoiseRGB(pending, valid, red.W, red.H, p)
		for i, rgb := range pending {
			px := [3]uint8{toByte(rgb[0]), toByte(rgb[1]), toByte(rgb[2])}
			for c := range px {
				afterAcc[c].add(float64(px[c])/255.0, rgb[c] > 1)
			}
			dst.SetRGBA(i%red.W, i/red.W, color.RGBA{R: px[0], G: px[1], B: px[2], A: 255})
		}
	}
	if stats.Denoise.Applied {
		stats.AfterStage += "_edge_aware_denoise"
	}
	if stats.Stars.Enabled {
		stats.AfterStage += "_stellar_highlight_compression"
	}
	if stats.BlackPoint.Enabled {
		stats.AfterStage += "_black_point_shadow_contrast"
	}
	for c, name := range []string{"red", "green", "blue"} {
		stats.Before[name] = beforeAcc[c].result()
		stats.After[name] = afterAcc[c].result()
	}
	return dst, stats, nil
}

func stretchedMean(img GrayImage, lo, hi float64, mode string, gamma float64) float64 {
	if len(img.Pix) == 0 {
		return 0
	}
	var sum float64
	var n int
	for _, px := range img.Pix {
		if math.IsNaN(px) || math.IsInf(px, 0) {
			continue
		}
		sum += applyAutoTone(applyStretch(normalize(px, lo, hi), mode), gamma)
		n++
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

func clamp(x, lo, hi float64) float64 {
	if x < lo {
		return lo
	}
	if x > hi {
		return hi
	}
	return x
}

func normalize(v, lo, hi float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	if v < lo {
		v = lo
	}
	if v > hi {
		v = hi
	}
	return clamp01((v - lo) / (hi - lo))
}

func applyStretch(x float64, mode string) float64 {
	x = clamp01(x)
	switch mode {
	case "linear":
		return x
	case "sqrt":
		return math.Sqrt(x)
	case "log":
		return math.Log1p(1000*x) / math.Log1p(1000)
	case "asinh":
		return math.Asinh(10*x) / math.Asinh(10)
	default:
		return x
	}
}

func clamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func toByte(x float64) uint8 {
	x = clamp01(x)
	return uint8(math.Round(x * 255))
}

func SavePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
