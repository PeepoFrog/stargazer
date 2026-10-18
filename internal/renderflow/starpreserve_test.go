package renderflow

import (
	"math"
	"sort"
	"testing"
)

func starFixture() (GrayImage, GrayImage, GrayImage) {
	const w, h = 15, 15
	var channels [3][]float64
	for c := range channels {
		channels[c] = make([]float64, w*h)
		for i := range channels[c] {
			channels[c][i] = 0.05
		}
	}
	wing := [3]float64{0.90, 0.70, 0.35}
	center := [3]float64{1.80, 1.10, 0.55}
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			i := (h/2+dy)*w + w/2 + dx
			for c := range channels {
				channels[c][i] = wing[c]
				if dy == 0 && dx == 0 {
					channels[c][i] = center[c]
				}
			}
		}
	}
	var result [3]GrayImage
	for c := range result {
		sorted := append([]float64(nil), channels[c]...)
		sort.Float64s(sorted)
		result[c] = GrayImage{W: w, H: h, Pix: channels[c], Sorted: sorted}
	}
	return result[0], result[1], result[2]
}

func starPreset() Preset {
	return Preset{
		Mode: "linear", RLow: 0, RHigh: 98,
		GLow: 0, GHigh: 98, BLow: 0, BHigh: 98,
		RGain: 1.15, GGain: 1.15, BGain: 1.15,
		StarPreserve: true, StarStrength: 1,
	}
}

func TestStarPreservationRestoresClippedColorAndLeavesBackgroundAlone(t *testing.T) {
	r, g, b := starFixture()
	p := starPreset()
	baseline := p
	baseline.StarPreserve = false
	original, _, err := RenderPresetWithStats(r, g, b, baseline)
	if err != nil {
		t.Fatal(err)
	}
	adjusted, stats, err := RenderPresetWithStats(r, g, b, p)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Stars.DetectedCandidates != 1 || stats.Stars.AdjustedPixels == 0 || stats.Stars.OverRangePixelsBefore == 0 {
		t.Fatalf("stellar source should be detected and adjusted: %+v", stats.Stars)
	}
	cx, cy := r.W/2, r.H/2
	if px := original.RGBAAt(cx, cy); px.R != 255 || px.G != 255 || px.B != 255 {
		t.Fatalf("baseline should clip synthetic star: %+v", px)
	}
	px := adjusted.RGBAAt(cx, cy)
	if !(px.R > px.G && px.R > px.B && px.G != px.B) {
		t.Fatalf("expected differentiated stellar channels after highlight compression: %+v", px)
	}
	if adjusted.RGBAAt(0, 0) != original.RGBAAt(0, 0) {
		t.Fatal("background pixel changed")
	}
}

func TestStarPreservationDisabledAndZeroStrengthKeepLegacyImage(t *testing.T) {
	r, g, b := starFixture()
	p := starPreset()
	p.StarPreserve = false
	baseline, _, err := RenderPresetWithStats(r, g, b, p)
	if err != nil {
		t.Fatal(err)
	}
	p.StarPreserve, p.StarStrength = true, 0
	zero, s, err := RenderPresetWithStats(r, g, b, p)
	if err != nil {
		t.Fatal(err)
	}
	if s.Stars.AdjustedPixels != 0 || s.Stars.DetectedCandidates != 0 {
		t.Fatalf("zero strength should skip stellar detection: %+v", s.Stars)
	}
	if string(baseline.Pix) != string(zero.Pix) {
		t.Fatal("zero strength should render byte-identical image")
	}
}

func TestStarPreservationSkipsBroadNonPointlikeEmission(t *testing.T) {
	const w, h = 15, 15
	pix := make([]float64, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			pix[y*w+x] = 0.05 + float64(x)/float64(w)*2
		}
	}
	sorted := append([]float64(nil), pix...)
	sort.Float64s(sorted)
	channel := GrayImage{W: w, H: h, Pix: pix, Sorted: sorted}
	p := starPreset()
	_, stats, err := RenderPresetWithStats(channel, channel, channel, p)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Stars.DetectedCandidates != 0 || stats.Stars.AdjustedPixels != 0 {
		t.Fatalf("extended gradient was mistakenly processed as stars: %+v", stats.Stars)
	}
}

func TestStarStrengthValidation(t *testing.T) {
	r, g, b := starFixture()
	for _, strength := range []float64{-0.1, 1.01, math.NaN(), math.Inf(1)} {
		p := starPreset()
		p.StarStrength = strength
		if _, _, err := RenderPresetWithStats(r, g, b, p); err == nil {
			t.Fatalf("expected invalid star strength %v to be rejected", strength)
		}
	}
}
