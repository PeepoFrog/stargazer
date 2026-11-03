package renderflow

import (
	"math"
	"testing"
)

func testDenoisePreset() Preset {
	return Preset{Denoise: true, DenoiseStrength: 0.75, DenoiseRadius: 2, DenoiseChroma: 0.85}
}

func TestDenoiseReducesNoise(t *testing.T) {
	const w, h = 35, 35
	src := make([][3]float64, w*h)
	valid := make([]bool, w*h)
	var before float64
	for i := range src {
		// Deterministic mixed luminance/chromatic high-frequency noise.
		n0 := 0.035 * math.Sin(float64(i)*11.4)
		n1 := 0.030 * math.Sin(float64(i)*7.1)
		n2 := 0.040 * math.Sin(float64(i)*9.8)
		src[i] = [3]float64{0.30 + n0, 0.30 + n1, 0.30 + n2}
		valid[i] = true
		if i/w > 3 && i/w < h-4 && i%w > 3 && i%w < w-4 {
			before += n0*n0 + n1*n1 + n2*n2
		}
	}
	out, stats := applyDenoiseRGB(src, valid, w, h, testDenoisePreset())
	var after float64
	for i := range out {
		if i/w > 3 && i/w < h-4 && i%w > 3 && i%w < w-4 {
			for c := 0; c < 3; c++ {
				d := out[i][c] - 0.30
				after += d * d
			}
		}
	}
	if !stats.Applied || stats.AdjustedPixels == 0 || after >= before*0.72 {
		t.Fatalf("filter ineffective: rms2 %.6f -> %.6f, stats=%+v", before, after, stats)
	}
}

func TestDenoisePreservesPointSourceAndMask(t *testing.T) {
	w, h := 11, 11
	src := make([][3]float64, w*h)
	valid := make([]bool, w*h)
	for y := 1; y < h; y++ {
		for x := 1; x < w; x++ {
			i := y*w + x
			src[i] = [3]float64{0.12, 0.14, 0.18}
			valid[i] = true
		}
	}
	center := 5*w + 5
	src[center] = [3]float64{0.90, 0.70, 0.20}
	out, stats := applyDenoiseRGB(src, valid, w, h, testDenoisePreset())
	if out[center] != src[center] || stats.ProtectedPixels == 0 {
		t.Fatalf("star peak was blurred: %v -> %v (%+v)", src[center], out[center], stats)
	}
	for x := 0; x < w; x++ {
		if out[x] != [3]float64{} {
			t.Fatalf("missing mosaic row was filled at x=%d", x)
		}
	}
}

func TestDenoiseDisableAndZeroStrengthLeavePixelsIdentical(t *testing.T) {
	src := [][3]float64{{0.2, 0.3, 0.4}, {0.1, 0.2, 0.3}}
	valid := []bool{true, true}
	for _, p := range []Preset{{}, {Denoise: true, DenoiseStrength: 0}} {
		out, stats := applyDenoiseRGB(src, valid, 2, 1, p)
		if &out[0] != &src[0] || stats.Applied {
			t.Fatalf("disabled filter applied: %+v", stats)
		}
	}
}

func TestDenoiseValidation(t *testing.T) {
	for _, p := range []Preset{
		{DenoiseStrength: 1.1}, {DenoiseStrength: -0.1}, {DenoiseStrength: math.NaN()},
		{DenoiseRadius: 4}, {DenoiseRadius: -1}, {DenoiseChroma: 1.1},
	} {
		if err := ValidateDenoise(p); err == nil {
			t.Fatalf("accepted invalid %+v", p)
		}
	}
	if err := ValidateDenoise(testDenoisePreset()); err != nil {
		t.Fatal(err)
	}
}

func TestDenoiseRenderPipeline(t *testing.T) {
	// Keep one bright center, verify final stats are populated.
	w, h := 7, 7
	images := [3]GrayImage{}
	for c := 0; c < 3; c++ {
		pix := make([]float64, w*h)
		for i := range pix {
			pix[i] = 0.2 + 0.045*math.Sin(float64(i)*float64(c+3)*3.7)
		}
		pix[3*w+3] = 1
		sorted := append([]float64(nil), pix...)
		// Use 0-100 percentile direct; render reads only sorted endpoints.
		// Preserve the full range without an external test helper.
		for i := 0; i < len(sorted); i++ {
			for j := i + 1; j < len(sorted); j++ {
				if sorted[j] < sorted[i] {
					sorted[i], sorted[j] = sorted[j], sorted[i]
				}
			}
		}
		images[c] = GrayImage{W: w, H: h, Pix: pix, Sorted: sorted}
	}
	p := Preset{Mode: "linear", RHigh: 100, GHigh: 100, BHigh: 100, RGain: 1, GGain: 1, BGain: 1,
		Denoise: true, DenoiseStrength: 0.55, DenoiseRadius: 1, DenoiseChroma: 0.8}
	_, stats, err := RenderPresetWithStats(images[0], images[1], images[2], p)
	if err != nil || !stats.Denoise.Applied || stats.Denoise.ValidPixels != w*h {
		t.Fatalf("pipeline failure: %+v %v", stats.Denoise, err)
	}
}
