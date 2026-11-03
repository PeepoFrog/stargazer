package renderflow

import (
	"math"
	"sort"
	"testing"
)

func TestBlackPointNeutralKeepsLegacyRendering(t *testing.T) {
	r, g, b := smallImage(0, 0.12, 0.4, 0.8, 1), smallImage(0, 0.2, 0.5, 0.9, 1), smallImage(0, 0.1, 0.6, 0.9, 1)
	base := Preset{Mode: "linear", RHigh: 100, GHigh: 100, BHigh: 100, RGain: 1, GGain: 1, BGain: 1}
	one, s1, err := RenderPresetWithStats(r, g, b, base)
	if err != nil {
		t.Fatal(err)
	}
	base.ShadowContrast = 1
	two, s2, err := RenderPresetWithStats(r, g, b, base)
	if err != nil {
		t.Fatal(err)
	}
	if string(one.Pix) != string(two.Pix) {
		t.Fatal("neutral settings modified legacy output")
	}
	if s1.BlackPoint.Enabled || s2.BlackPoint.Enabled {
		t.Fatal("neutral stats unexpectedly enabled")
	}
}

func TestBlackPointPreservesRGBRatiosAndHighlights(t *testing.T) {
	rgb := [3]float64{0.3, 0.2, 0.1}
	out, crushed, changed := applyBlackPointRGB(rgb, 0.05, 1.4)
	if crushed || !changed {
		t.Fatalf("unexpected flags: %t %t", crushed, changed)
	}
	if math.Abs(out[0]/out[1]-1.5) > 1e-12 || math.Abs(out[1]/out[2]-2) > 1e-12 {
		t.Fatalf("hue changed: %v", out)
	}
	for c := range rgb {
		if out[c] >= rgb[c] {
			t.Fatalf("expected darker shadows: %v -> %v", rgb, out)
		}
	}
	hi := [3]float64{1.15, 1.3, 1.2}
	unchanged, crushed, changed := applyBlackPointRGB(hi, 0.15, 2)
	if unchanged != hi || crushed || changed {
		t.Fatalf("highlights changed: %v", unchanged)
	}
}

func TestBlackPointCrushesBelowThresholdAndPreservesMosaic(t *testing.T) {
	dark, crushed, changed := applyBlackPointRGB([3]float64{0.01, 0.02, 0.03}, 0.03, 1)
	if dark != [3]float64{} || !crushed || !changed {
		t.Fatalf("dark not blackened: %v %v %v", dark, crushed, changed)
	}
	blank, crushed, changed := applyBlackPointRGB([3]float64{}, 0.03, 2)
	if blank != [3]float64{} || crushed || changed {
		t.Fatal("black mosaic footprint altered")
	}
}

func TestBlackPointUpdatesStatsAndPixels(t *testing.T) {
	r := smallImage(0, 0.1, 0.25, 0.5, 1)
	g := smallImage(0, 0.1, 0.25, 0.5, 1)
	b := smallImage(0, 0.1, 0.25, 0.5, 1)
	p := Preset{Mode: "linear", RHigh: 100, GHigh: 100, BHigh: 100, RGain: 1, GGain: 1, BGain: 1, BlackPoint: 0.15, ShadowContrast: 1.2}
	img, stats, err := RenderPresetWithStats(r, g, b, p)
	if err != nil {
		t.Fatal(err)
	}
	if img.RGBAAt(1, 0).R != 0 || img.RGBAAt(4, 0).R != 255 {
		t.Fatalf("bad low/high values: %v %v", img.RGBAAt(1, 0), img.RGBAAt(4, 0))
	}
	if stats.BlackPoint.BlackenedPixels != 1 || stats.BlackPoint.AdjustedPixels != 3 || !stats.BlackPoint.Enabled {
		t.Fatalf("incorrect stats: %+v", stats.BlackPoint)
	}
	if stats.After["red"].Mean >= stats.Before["red"].Mean {
		t.Fatal("expected lower average brightness")
	}
}

func TestBlackPointValidation(t *testing.T) {
	for _, p := range []Preset{{BlackPoint: -0.01}, {BlackPoint: 0.41}, {BlackPoint: math.NaN()}, {ShadowContrast: 0.3}, {ShadowContrast: 3.1}, {ShadowContrast: math.Inf(1)}} {
		if err := ValidateBlackPoint(p); err == nil {
			t.Fatalf("expected invalid settings for %+v", p)
		}
	}
	for _, p := range []Preset{{}, {ShadowContrast: 1}, {ShadowContrast: 3, BlackPoint: 0.4}} {
		if err := ValidateBlackPoint(p); err != nil {
			t.Fatalf("valid settings rejected: %v", err)
		}
	}
}

func TestBlackPointWorksWithAutoStretchAndStarPreservation(t *testing.T) {
	w, h := 9, 9
	vals := make([]float64, w*h)
	for i := range vals {
		vals[i] = 0.05 + float64(i%5)/40
	}
	vals[4*w+4] = 3
	img := func() GrayImage { return testGrayFromPixels(w, h, vals) }
	p := Preset{Mode: "sqrt", RHigh: 100, GHigh: 100, BHigh: 100, RGain: 1, GGain: 1, BGain: 1, AutoStretch: true, AutoStretchTarget: 0.4, StarPreserve: true, StarStrength: 0.8, BlackPoint: 0.03, ShadowContrast: 1.1}
	_, stats, err := RenderPresetWithStats(img(), img(), img(), p)
	if err != nil {
		t.Fatal(err)
	}
	if !stats.BlackPoint.Enabled || !stats.AutoStretch.Enabled || !stats.Stars.Enabled {
		t.Fatalf("expected combined features: %+v", stats)
	}
}

func testGrayFromPixels(w, h int, src []float64) GrayImage {
	pix := append([]float64(nil), src...)
	sorted := append([]float64(nil), src...)
	// Standard library sort is used for small deterministic test input.
	sort.Float64s(sorted)
	return GrayImage{W: w, H: h, Pix: pix, Sorted: sorted}
}
