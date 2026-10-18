package renderflow

import (
	"encoding/json"
	"math"
	"testing"
)

func TestAutoStretchAdaptsToDarkInputAndReportsBounds(t *testing.T) {
	channel := smallImage(0, 0.0001, 0.0002, 0.001, 0.004, 0.01, 0.04, 0.08, 0.3, 1)
	p := Preset{Mode: "linear", RGain: 1, GGain: 1, BGain: 1,
		RHigh: 100, GHigh: 100, BHigh: 100,
		AutoStretch: true, AutoStretchTarget: 0.4}
	original, _, err := RenderPresetWithStats(channel, channel, channel, Preset{
		Mode: "linear", RGain: 1, GGain: 1, BGain: 1,
		RHigh: 100, GHigh: 100, BHigh: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	adaptive, stats, err := RenderPresetWithStats(channel, channel, channel, p)
	if err != nil {
		t.Fatal(err)
	}
	if !stats.AutoStretch.Enabled || stats.AutoStretch.Samples < 1 {
		t.Fatalf("unexpected stretch statistics %+v", stats.AutoStretch)
	}
	if stats.AutoStretch.Gamma >= 1 {
		t.Fatalf("dark target should brighten, gamma %.3f", stats.AutoStretch.Gamma)
	}
	if adaptive.RGBAAt(5, 0).R <= original.RGBAAt(5, 0).R {
		t.Fatalf("faint pixel was not lifted: auto %d vs manual %d", adaptive.RGBAAt(5, 0).R, original.RGBAAt(5, 0).R)
	}
	if stats.AutoStretch.Bounds["red"].HighRaw <= stats.AutoStretch.Bounds["red"].LowRaw {
		t.Fatalf("bad bounds %+v", stats.AutoStretch.Bounds["red"])
	}
	bytes, err := json.Marshal(stats)
	if err != nil {
		t.Fatal(err)
	}
	if len(bytes) < 100 {
		t.Fatalf("missing JSON stats: %s", bytes)
	}
}

func TestAutoStretchRejectsInvalidTarget(t *testing.T) {
	channel := smallImage(0, 1)
	p := Preset{Mode: "linear", AutoStretch: true, AutoStretchTarget: 1.5, RGain: 1, GGain: 1, BGain: 1}
	_, _, err := RenderPresetWithStats(channel, channel, channel, p)
	if err == nil {
		t.Fatal("expected invalid target error")
	}
}

func TestAutoStretchZeroPaddingAndUniformScene(t *testing.T) {
	channel := smallImage(0, 0, 0, 0, 0, 0, 0, 0, 10, 20, 30, 40)
	bounds := autoBounds(channel)
	if !bounds.MaskedZeros || bounds.LowRaw < 9.99 {
		t.Fatalf("mosaic padding should be excluded from bounds: %+v", bounds)
	}
	flat := smallImage(5, 5, 5, 5, 5, 5, 5, 5, 5, 5)
	p := Preset{Mode: "sqrt", RGain: 1, GGain: 1, BGain: 1, AutoStretch: true, AutoStretchTarget: 0.4}
	img, stats, err := RenderPresetWithStats(flat, flat, flat, p)
	if err != nil {
		t.Fatal(err)
	}
	if math.IsNaN(stats.AutoStretch.Gamma) || math.IsInf(stats.AutoStretch.Gamma, 0) {
		t.Fatal("invalid gamma")
	}
	if img.RGBAAt(0, 0).R != 0 {
		t.Fatalf("flat frame should remain black; got %+v", img.RGBAAt(0, 0))
	}
}

func TestAutoStretchDisabledIsManual(t *testing.T) {
	channel := smallImage(0, 0.25, 0.5, 1)
	p := Preset{Mode: "linear", RHigh: 100, GHigh: 100, BHigh: 100,
		RGain: 1, GGain: 1, BGain: 1, AutoStretch: false}
	img, stats, err := RenderPresetWithStats(channel, channel, channel, p)
	if err != nil {
		t.Fatal(err)
	}
	if stats.AutoStretch.Enabled || stats.AutoStretch.Gamma != 1 {
		t.Fatalf("manual behavior changed: %+v", stats.AutoStretch)
	}
	if got := img.RGBAAt(1, 0).R; got != 64 {
		t.Fatalf("expected manual=64, got=%d", got)
	}
}
