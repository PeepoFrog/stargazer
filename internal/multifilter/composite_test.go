package multifilter

import (
	"math"
	"testing"
)

func makeBands(n, w, h int) []Band {
	b := make([]Band, n)
	for f := range b {
		p := make([]float64, w*h)
		for i := range p {
			p[i] = float64(1+((i+f)%17))*0.5 + float64(f)
		}
		b[f] = Band{Filter: []string{"F560W", "F770W", "F1000W", "F1130W", "F1280W", "F1500W", "F1800W", "F2100W", "F2550W"}[f], Wavelength: []float64{5.6, 7.7, 10, 11.3, 12.8, 15, 18, 21, 25.5}[f], Width: w, Height: h, Pixels: p}
	}
	return b
}

func defaultTestOptions() MixOptions {
	return MixOptions{Mode: "grouped", Stretch: "sqrt", BlackPoint: 0.02, AutoWB: true, RGain: 1, GGain: 1, BGain: 1, LuminanceStrength: 0.7}
}

func TestAutomaticNineBandGroups(t *testing.T) {
	b := makeBands(9, 4, 8)
	g, err := groupBands(b, [3][]string{})
	if err != nil {
		t.Fatal(err)
	}
	if len(g[0]) != 4 || len(g[1]) != 3 || len(g[2]) != 2 {
		t.Fatalf("expected R=4 G=3 B=2, got R=%d G=%d B=%d", len(g[0]), len(g[1]), len(g[2]))
	}
	if b[g[0][0]].Filter != "F1500W" || b[g[2][0]].Filter != "F560W" {
		t.Fatalf("unexpected wavelengths in groups: %+v", g)
	}
}

func TestCompositePreservesFootprintAndBuildsRGB(t *testing.T) {
	b := makeBands(9, 8, 8)
	for c := range b {
		b[c].Pixels[0] = math.NaN()
	}
	out, s, err := composite(b, defaultTestOptions())
	if err != nil {
		t.Fatal(err)
	}
	if out.Bounds().Dx() != 8 || out.Bounds().Dy() != 8 {
		t.Fatalf("unexpected bounds %v", out.Bounds())
	}
	if got := out.RGBAAt(0, 0); got.R != 0 || got.G != 0 || got.B != 0 || got.A != 255 {
		t.Fatalf("footprint got %v", got)
	}
	if s.PixelsWithRGB != 63 || s.PixelsMasked != 1 || s.PixelsWithFullCoverage != 63 {
		t.Fatalf("unexpected summary %+v", s)
	}
	if len(s.Groups["red"]) != 4 || len(s.Groups["green"]) != 3 || len(s.Groups["blue"]) != 2 {
		t.Fatalf("unexpected grouping %+v", s.Groups)
	}
	if got := out.RGBAAt(3, 4); got.R == 0 && got.G == 0 && got.B == 0 {
		t.Fatal("all channels black")
	}
}

func TestManualGroupsValidation(t *testing.T) {
	b := makeBands(9, 5, 5)
	o := defaultTestOptions()
	o.Groups = [3][]string{{"F1800W", "F2100W"}, {"F1130W"}, {"F560W", "F770W"}}
	_, s, err := composite(b, o)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Groups["red"]) != 2 || len(s.Groups["green"]) != 1 {
		t.Fatal(s.Groups)
	}
	o.Groups[0] = []string{"F560W"}
	_, _, err = composite(b, o)
	if err == nil {
		t.Fatal("expected duplicate group error")
	}
	o.Groups = [3][]string{{"F1800W"}, {"F1130W"}, {"MISSING"}}
	_, _, err = composite(b, o)
	if err == nil {
		t.Fatal("expected missing filter error")
	}
}

func TestLuminanceAndDifferentShapes(t *testing.T) {
	b := makeBands(9, 5, 5)
	o := defaultTestOptions()
	o.Mode = "luminance_rgb"
	_, s, err := composite(b, o)
	if err != nil {
		t.Fatal(err)
	}
	if s.Mode != "luminance_rgb" {
		t.Fatal(s.Mode)
	}
	b[0].Width = 4
	_, _, err = composite(b, o)
	if err == nil {
		t.Fatal("expected shape error")
	}
}

func TestZeroFootprintMask(t *testing.T) {
	b := makeBands(3, 5, 5)
	for c := range b {
		for i := 0; i < 10; i++ {
			b[c].Pixels[i] = 0
		}
	}
	_, s, err := composite(b, defaultTestOptions())
	if err != nil {
		t.Fatal(err)
	}
	if s.PixelsMasked != 10 {
		t.Fatalf("masked=%d expected=10", s.PixelsMasked)
	}
	for _, bs := range s.Bands {
		if !bs.MaskZero {
			t.Fatalf("expected zero mask %s", bs.Filter)
		}
	}
}

func TestValidation(t *testing.T) {
	b := makeBands(3, 5, 5)
	o := defaultTestOptions()
	o.Mode = "bad"
	_, _, err := composite(b, o)
	if err == nil {
		t.Fatal("bad mode accepted")
	}
	o = defaultTestOptions()
	o.BlackPoint = 1
	_, _, err = composite(b, o)
	if err == nil {
		t.Fatal("bad black point accepted")
	}
}
