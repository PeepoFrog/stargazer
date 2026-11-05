package multifilter

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"sort"
	"strings"
)

// Band holds a spatially aligned FITS plane. Invalid/blank pixels are excluded
// from the composite; the original FITS data are never modified.
type Band struct {
	Filter        string
	Wavelength    float64
	Width, Height int
	Pixels        []float64
	Low, High     float64
	MaskZero      bool
}

type MixOptions struct {
	Mode                string
	Stretch             string
	BlackPoint          float64
	ShadowContrast      float64
	GreenSuppress       float64
	AutoWB              bool
	LuminanceStrength   float64
	RGain, GGain, BGain float64
	// Index 0=red, 1=green, 2=blue. Filter lists may be empty, in which
	// case automatic wavelength grouping assigns every band exactly once.
	Groups [3][]string
}

type BandSummary struct {
	Filter     string  `json:"filter"`
	Wavelength float64 `json:"wavelength_microns"`
	Low        float64 `json:"low_raw"`
	High       float64 `json:"high_raw"`
	MaskZero   bool    `json:"masked_zero_footprint"`
}

type MixSummary struct {
	Mode                   string              `json:"mode"`
	Width                  int                 `json:"width"`
	Height                 int                 `json:"height"`
	Groups                 map[string][]string `json:"groups"`
	Bands                  []BandSummary       `json:"bands"`
	AutoWBGains            map[string]float64  `json:"auto_wb_gains"`
	PixelsWithFullCoverage int                 `json:"pixels_with_full_coverage"`
	PixelsWithRGB          int                 `json:"pixels_with_rgb"`
	PixelsMasked           int                 `json:"pixels_masked"`
}

func (b Band) valid(i int) bool {
	if i < 0 || i >= len(b.Pixels) {
		return false
	}
	v := b.Pixels[i]
	return !math.IsNaN(v) && !math.IsInf(v, 0) && !(b.MaskZero && v == 0)
}

// prepareBands samples per-filter percentiles, avoiding invalid and zero-padded
// regions. Each band is stretched independently before mixing.
func prepareBands(bands []Band) ([]Band, error) {
	if len(bands) < 3 {
		return nil, errors.New("at least 3 compatible filters required")
	}
	w, h := bands[0].Width, bands[0].Height
	if w <= 0 || h <= 0 {
		return nil, errors.New("invalid dimensions")
	}
	result := append([]Band(nil), bands...)
	for k := range result {
		b := &result[k]
		if b.Width != w || b.Height != h || len(b.Pixels) != w*h {
			return nil, fmt.Errorf("filter %s has incompatible dimensions", b.Filter)
		}
		zeros, finite := 0, 0
		for _, v := range b.Pixels {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				continue
			}
			finite++
			if v == 0 {
				zeros++
			}
		}
		if finite == 0 {
			return nil, fmt.Errorf("filter %s has no finite pixels", b.Filter)
		}
		b.MaskZero = float64(zeros)/float64(finite) > 0.05
		// Use up to 250K samples to bound sorting memory for very large FITS.
		stride := (len(b.Pixels) + 249999) / 250000
		if stride < 1 {
			stride = 1
		}
		values := make([]float64, 0, len(b.Pixels)/stride+1)
		for i := 0; i < len(b.Pixels); i += stride {
			if b.valid(i) {
				values = append(values, b.Pixels[i])
			}
		}
		// A sparse footprint may be missed by fixed-stride sampling.
		if len(values) < 8 {
			values = values[:0]
			for i := range b.Pixels {
				if b.valid(i) {
					values = append(values, b.Pixels[i])
				}
			}
		}
		if len(values) < 2 {
			return nil, fmt.Errorf("filter %s has insufficient valid pixels", b.Filter)
		}
		sort.Float64s(values)
		b.Low = percentile(values, 0.5)
		b.High = percentile(values, 99.8)
		if b.High <= b.Low {
			b.High = b.Low + math.Max(1e-9, math.Abs(b.Low)*1e-8)
		}
	}
	return result, nil
}

func percentile(sorted []float64, percent float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	x := float64(len(sorted)-1) * percent / 100
	lo := int(math.Floor(x))
	hi := int(math.Ceil(x))
	return sorted[lo]*(1-(x-float64(lo))) + sorted[hi]*(x-float64(lo))
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func stretched(b Band, i int, mode string) float64 {
	x := clamp01((b.Pixels[i] - b.Low) / (b.High - b.Low))
	switch mode {
	case "linear":
		return x
	case "sqrt":
		return math.Sqrt(x)
	case "asinh":
		return math.Asinh(8*x) / math.Asinh(8)
	default:
		return x
	}
}

// groupBands allocates filters by wavelength ranks, with 2/3/4 groups for
// nine bands. The red group contains the longest observed wavelengths.
func groupBands(bands []Band, requested [3][]string) ([3][]int, error) {
	var groups [3][]int
	index := map[string]int{}
	ordered := make([]int, len(bands))
	for i, b := range bands {
		f := strings.ToUpper(b.Filter)
		if _, exists := index[f]; exists {
			return groups, fmt.Errorf("duplicate filter %s", f)
		}
		index[f] = i
		ordered[i] = i
	}
	manual := false
	for _, g := range requested {
		if len(g) > 0 {
			manual = true
		}
	}
	if manual {
		used := map[int]bool{}
		for c, g := range requested {
			for _, raw := range g {
				f := strings.ToUpper(strings.TrimSpace(raw))
				i, ok := index[f]
				if !ok {
					return groups, fmt.Errorf("requested %s is unavailable or incompatible", f)
				}
				if used[i] {
					return groups, fmt.Errorf("filter %s assigned to multiple RGB groups", f)
				}
				used[i] = true
				groups[c] = append(groups[c], i)
			}
			if len(groups[c]) == 0 {
				return groups, errors.New("manual RGB groups must all be nonempty")
			}
		}
		return groups, nil
	}
	sort.Slice(ordered, func(i, j int) bool { return bands[ordered[i]].Wavelength < bands[ordered[j]].Wavelength })
	n := len(ordered)
	blueCount := int(math.Round(float64(n) * 0.25))
	if blueCount < 1 {
		blueCount = 1
	}
	greenCount := int(math.Round(float64(n) * 0.35))
	if greenCount < 1 {
		greenCount = 1
	}
	if blueCount+greenCount >= n {
		greenCount = n - blueCount - 1
	}
	if greenCount < 1 {
		greenCount = 1
		blueCount = n - 2
	}
	groups[2] = append(groups[2], ordered[:blueCount]...)
	groups[1] = append(groups[1], ordered[blueCount:blueCount+greenCount]...)
	groups[0] = append(groups[0], ordered[blueCount+greenCount:]...)
	return groups, nil
}

func validateMixOptions(opts MixOptions) error {
	if opts.Mode != "grouped" && opts.Mode != "luminance_rgb" {
		return errors.New("mode must be grouped or luminance_rgb")
	}
	if opts.Stretch != "sqrt" && opts.Stretch != "asinh" && opts.Stretch != "linear" {
		return errors.New("stretch must be linear, sqrt, or asinh")
	}
	if math.IsNaN(opts.BlackPoint) || opts.BlackPoint < 0 || opts.BlackPoint >= 0.9 {
		return errors.New("black-point must be in [0,0.9)")
	}
	if math.IsNaN(opts.LuminanceStrength) || opts.LuminanceStrength < 0 || opts.LuminanceStrength > 1 {
		return errors.New("luminance-strength must be in [0,1]")
	}
	if math.IsNaN(opts.GreenSuppress) || opts.GreenSuppress < 0 || opts.GreenSuppress > 1 {
		return errors.New("green suppression must be in [0,1]")
	}
	if math.IsNaN(opts.ShadowContrast) || math.IsInf(opts.ShadowContrast, 0) ||
		(opts.ShadowContrast != 0 && (opts.ShadowContrast < 0.5 || opts.ShadowContrast > 3)) {
		return errors.New("shadow contrast must be in [0.5,3]")
	}
	for _, gain := range []float64{opts.RGain, opts.GGain, opts.BGain} {
		if math.IsNaN(gain) || math.IsInf(gain, 0) || gain < 0 || gain > 10 {
			return errors.New("RGB gains must be between 0 and 10")
		}
	}
	return nil
}

// composite mixes separately normalized FITS planes. A pixel is emitted only
// when each RGB group has data, preventing RGB artifacts on mosaic boundaries.
func composite(input []Band, opts MixOptions) (*image.RGBA, MixSummary, error) {
	if err := validateMixOptions(opts); err != nil {
		return nil, MixSummary{}, err
	}
	bands, err := prepareBands(input)
	if err != nil {
		return nil, MixSummary{}, err
	}
	groups, err := groupBands(bands, opts.Groups)
	if err != nil {
		return nil, MixSummary{}, err
	}
	n := bands[0].Width * bands[0].Height
	summary := MixSummary{Mode: opts.Mode, Width: bands[0].Width, Height: bands[0].Height, Groups: map[string][]string{}, AutoWBGains: map[string]float64{}}
	channelNames := [3]string{"red", "green", "blue"}
	for c, name := range channelNames {
		for _, j := range groups[c] {
			summary.Groups[name] = append(summary.Groups[name], bands[j].Filter)
		}
	}
	for _, b := range bands {
		summary.Bands = append(summary.Bands, BandSummary{b.Filter, b.Wavelength, b.Low, b.High, b.MaskZero})
	}
	// One pass computes the RGB composite and an optional all-band luminance.
	rgb := make([][3]float64, n)
	valid := make([]bool, n)
	sums := [3]float64{}
	for i := 0; i < n; i++ {
		var values [3]float64
		allPresent := true
		for c, g := range groups {
			sum, count := 0.0, 0
			for _, j := range g {
				b := bands[j]
				if b.valid(i) {
					sum += stretched(b, i, opts.Stretch)
					count++
				}
			}
			if count == 0 {
				allPresent = false
				break
			}
			values[c] = sum / float64(count)
		}
		if !allPresent {
			summary.PixelsMasked++
			continue
		}
		if opts.Mode == "luminance_rgb" {
			lSum, lCount := 0.0, 0
			for _, b := range bands {
				if b.valid(i) {
					lSum += stretched(b, i, opts.Stretch)
					lCount++
				}
			}
			if lCount > 0 {
				luminance := lSum / float64(lCount)
				rgbBrightness := 0.2126*values[0] + 0.7152*values[1] + 0.0722*values[2]
				if rgbBrightness > 1e-6 {
					ratio := clamp(luminance/rgbBrightness, 0.6, 1.6)
					factor := 1 + opts.LuminanceStrength*(ratio-1)
					for c := range values {
						values[c] *= factor
					}
				}
			}
		}
		valid[i] = true
		summary.PixelsWithRGB++
		full := true
		for _, b := range bands {
			if !b.valid(i) {
				full = false
				break
			}
		}
		if full {
			summary.PixelsWithFullCoverage++
		}
		rgb[i] = values
		for c := range values {
			sums[c] += values[c]
		}
	}
	auto := [3]float64{1, 1, 1}
	if opts.AutoWB && summary.PixelsWithRGB > 0 {
		target := (sums[0] + sums[1] + sums[2]) / 3
		for c := range auto {
			if sums[c] > 0 {
				auto[c] = clamp(target/sums[c], 0.7, 1.4)
			}
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, bands[0].Width, bands[0].Height))
	for i := 0; i < n; i++ {
		dst.Pix[4*i+3] = 255
	}
	gains := [3]float64{opts.RGain, opts.GGain, opts.BGain}
	for c, name := range channelNames {
		summary.AutoWBGains[name] = auto[c]
	}
	for i, v := range rgb {
		if !valid[i] {
			continue
		}
		for c := range v {
			v[c] = clamp01(v[c] * auto[c] * gains[c])
		}
		// Profile color correction is optional; zero preserves the experimental output.
		if opts.GreenSuppress > 0 {
			excess := math.Max(0, v[1]-(v[0]+v[2])*0.5)
			v[1] = math.Max(0, v[1]-excess*opts.GreenSuppress)
		}
		if opts.ShadowContrast != 0 && opts.ShadowContrast != 1 {
			// Shadows only: equal RGB scale keeps color ratios intact.
			lum := (v[0] + v[1] + v[2]) / 3
			if lum > 0 && lum < 0.60 {
				mapped := 0.60 * math.Pow(lum/0.60, opts.ShadowContrast)
				scale := mapped / lum
				for c := range v {
					v[c] *= scale
				}
			}
		}
		for c := range v {
			v[c] = clamp01((v[c] - opts.BlackPoint) / (1 - opts.BlackPoint))
		}
		dst.SetRGBA(i%bands[0].Width, i/bands[0].Width, color.RGBA{
			R: uint8(math.Round(v[0] * 255)), G: uint8(math.Round(v[1] * 255)), B: uint8(math.Round(v[2] * 255)), A: 255,
		})
	}
	return dst, summary, nil
}
