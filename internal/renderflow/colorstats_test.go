package renderflow

import (
	"math"
	"sort"
	"testing"
)

func smallImage(v ...float64) GrayImage {
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	return GrayImage{W: len(v), H: 1, Pix: v, Sorted: s}
}

func TestColorStatsWithoutCorrection(t *testing.T) {
	r := smallImage(0, 0.5, 1)
	g := smallImage(0, 0.5, 1)
	b := smallImage(0, 0.5, 1)
	p := Preset{Mode: "linear", RLow: 0, GLow: 0, BLow: 0, RHigh: 100, GHigh: 100, BHigh: 100, RGain: 1, GGain: 1, BGain: 1}
	img, s, err := RenderPresetWithStats(r, g, b, p)
	if err != nil {
		t.Fatal(err)
	}
	if s.PixelCount != 3 {
		t.Fatalf("got %d pixels", s.PixelCount)
	}
	if s.AutoWBGains["green"] != 1 {
		t.Fatalf("unexpected autoWB: %+v", s.AutoWBGains)
	}
	if math.Abs(s.Before["red"].Mean-0.5) > 1e-8 {
		t.Fatalf("incorrect before mean: %+v", s.Before["red"])
	}
	if s.After["red"].AtFullPixels != 1 {
		t.Fatalf("incorrect full count: %+v", s.After["red"])
	}
	if s.After["red"].ClippedHighPixels != 0 {
		t.Fatalf("unexpected clipping: %+v", s.After["red"])
	}
	if px := img.RGBAAt(1, 0); px.R != 128 || px.G != 128 || px.B != 128 {
		t.Fatalf("unexpected pixel %+v", px)
	}
}

func TestGreenSuppressionAndClipping(t *testing.T) {
	// Output before green suppression would have green = 1.5 at the bright pixel.
	r := smallImage(0, 1)
	g := smallImage(0, 1)
	b := smallImage(0, 1)
	p := Preset{Mode: "linear", RHigh: 100, GHigh: 100, BHigh: 100, RGain: 1, GGain: 1.5, BGain: 1, GreenSuppress: 1}
	img, s, err := RenderPresetWithStats(r, g, b, p)
	if err != nil {
		t.Fatal(err)
	}
	if got := img.RGBAAt(1, 0).G; got != 255 {
		t.Fatalf("green value: got %d", got)
	}
	if s.After["green"].ClippedHighPixels != 0 {
		t.Fatalf("green should be corrected before clipping: %+v", s.After["green"])
	}
	p.GreenSuppress = 0
	_, s, err = RenderPresetWithStats(r, g, b, p)
	if err != nil {
		t.Fatal(err)
	}
	if s.After["green"].ClippedHighPixels != 1 {
		t.Fatalf("green clipping wasn't counted: %+v", s.After["green"])
	}
	if math.Abs(s.After["green"].ClippedHighPercent-50) > 1e-9 {
		t.Fatalf("unexpected clipped pct: %f", s.After["green"].ClippedHighPercent)
	}
}

func TestAutoWBReportsActualGains(t *testing.T) {
	r := smallImage(0, 0.2, 1)
	g := smallImage(0, 0.5, 1)
	b := smallImage(0, 0.9, 1)
	p := Preset{Mode: "linear", RHigh: 100, GHigh: 100, BHigh: 100, RGain: 1, GGain: 1, BGain: 1, AutoWB: true}
	_, s, err := RenderPresetWithStats(r, g, b, p)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(s.AutoWBGains["red"]-1) < 0.001 {
		t.Fatalf("expected red to be auto-balanced, got %+v", s.AutoWBGains)
	}
	if s.EffectiveGains["red"] != s.AutoWBGains["red"] {
		t.Fatalf("unexpected effective gains: %+v", s.EffectiveGains)
	}
}

func TestBadShape(t *testing.T) {
	_, _, err := RenderPresetWithStats(smallImage(0), smallImage(0, 1), smallImage(0), Preset{})
	if err == nil {
		t.Fatal("expected shape error")
	}
}
