package renderflow

import (
	"encoding/json"
	"math"
	"sort"
	"testing"
)

func testBackgroundRGB() (GrayImage, GrayImage, GrayImage) {
	var channels [3]GrayImage
	for c := range channels {
		channels[c].W, channels[c].H = 20, 20
		channels[c].Pix = make([]float64, 400)
		for i := range channels[c].Pix {
			switch {
			case i%7 == 0: // mosaic footprint
				channels[c].Pix[i] = 0
			case i%29 == 0: // bright stars
				channels[c].Pix[i] = 7
			default:
				channels[c].Pix[i] = 1.0 + 0.20*float64(i%17)/17.0
			}
		}
		channels[c].Sorted = append([]float64(nil), channels[c].Pix...)
		sort.Float64s(channels[c].Sorted)
	}
	return channels[0], channels[1], channels[2]
}

func testBackgroundPreset() Preset {
	return Preset{
		Mode: "linear", RLow: 0, GLow: 0, BLow: 0, RHigh: 100, GHigh: 100, BHigh: 100,
		RGain: 1.4, GGain: 1.1, BGain: 0.75,
		BackgroundNeutralize: true, BackgroundStrength: 0.70,
	}
}

func TestBackgroundReducesCastAndPreservesBlankFootprints(t *testing.T) {
	r, g, b := testBackgroundRGB()
	preset := testBackgroundPreset()
	balanced, stats, err := RenderPresetWithStats(r, g, b, preset)
	if err != nil {
		t.Fatal(err)
	}
	if !stats.Background.Applied || stats.Background.Status != "applied" || stats.Background.SelectedPixels < minBackgroundSamples {
		t.Fatalf("correction not applied: %+v", stats.Background)
	}
	baseline := preset
	baseline.BackgroundNeutralize = false
	original, _, err := RenderPresetWithStats(r, g, b, baseline)
	if err != nil {
		t.Fatal(err)
	}
	// Use a normal unsaturated background pixel, not a star or mosaic edge.
	idx := 18 // 18%7!=0 and 18%29!=0
	oldPx := original.RGBAAt(idx%20, idx/20)
	newPx := balanced.RGBAAt(idx%20, idx/20)
	spread := func(r, g, b uint8) float64 {
		v := []float64{float64(r), float64(g), float64(b)}
		sort.Float64s(v)
		return v[2] - v[0]
	}
	if !(spread(newPx.R, newPx.G, newPx.B) < spread(oldPx.R, oldPx.G, oldPx.B)) {
		t.Fatalf("expected background cast reduction: before=%v after=%v", oldPx, newPx)
	}
	if px := balanced.RGBAAt(0, 0); px.R != 0 || px.G != 0 || px.B != 0 {
		t.Fatalf("blank FITS footprint became tinted: %+v", px)
	}
	if math.Abs(stats.Background.OffsetsSubtracted["red"]-stats.Background.OffsetsSubtracted["blue"]) < 0.001 {
		t.Fatalf("expected channel-dependent correction: %+v", stats.Background)
	}
	payload, err := json.Marshal(stats)
	if err != nil {
		t.Fatal(err)
	}
	if len(payload) == 0 {
		t.Fatal("missing statistics JSON")
	}
}

func TestBackgroundOffDoesNotChangeExistingRendering(t *testing.T) {
	r, g, b := testBackgroundRGB()
	base := testBackgroundPreset()
	base.BackgroundNeutralize = false
	img1, stats, err := RenderPresetWithStats(r, g, b, base)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Background.Applied || stats.Background.Status != "disabled" {
		t.Fatalf("unexpected background work: %+v", stats.Background)
	}
	base.BackgroundStrength = 0
	img2, _, err := RenderPresetWithStats(r, g, b, base)
	if err != nil {
		t.Fatal(err)
	}
	if string(img1.Pix) != string(img2.Pix) {
		t.Fatal("disabled neutralization changed render")
	}
}

func TestBackgroundFailsSafelyWithBlankFrame(t *testing.T) {
	blank := GrayImage{W: 10, H: 10, Pix: make([]float64, 100), Sorted: make([]float64, 100)}
	p := testBackgroundPreset()
	img, stats, err := RenderPresetWithStats(blank, blank, blank, p)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Background.Applied || stats.Background.Status != "insufficient_dark_pixels" {
		t.Fatalf("expected neutralization to skip blank frame, got %+v", stats.Background)
	}
	if img.RGBAAt(2, 2).R != 0 {
		t.Fatal("blank frame changed")
	}
}

func TestInvalidBackgroundStrength(t *testing.T) {
	r, g, b := testBackgroundRGB()
	p := testBackgroundPreset()
	for _, v := range []float64{-0.1, 1.1, math.NaN(), math.Inf(1)} {
		p.BackgroundStrength = v
		if _, _, err := RenderPresetWithStats(r, g, b, p); err == nil {
			t.Fatalf("expected invalid background strength error for %v", v)
		}
	}
}

func TestBackgroundZeroStrengthSkipsCorrection(t *testing.T) {
	r, g, b := testBackgroundRGB()
	p := testBackgroundPreset()
	p.BackgroundStrength = 0
	_, stats, err := RenderPresetWithStats(r, g, b, p)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Background.Applied || stats.Background.Status != "zero_strength" {
		t.Fatalf("expected no correction: %+v", stats.Background)
	}
}
