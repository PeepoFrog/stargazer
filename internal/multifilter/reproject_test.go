package multifilter

import (
	"math"
	"strconv"
	"strings"
	"testing"
)

func makeWCS(crpix1, crpix2 float64) map[string]string {
	return map[string]string{
		"CTYPE1": "'RA---TAN'", "CTYPE2": "'DEC--TAN'", "RADESYS": "'ICRS'",
		"CRPIX1": num(crpix1), "CRPIX2": num(crpix2), "CRVAL1": "210.25", "CRVAL2": "35.75",
		"CD1_1": "-0.00003", "CD1_2": "0.000001", "CD2_1": "0.000001", "CD2_2": "0.00003",
	}
}
func num(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

func TestReprojectPixelWorldRoundTrip(t *testing.T) {
	w, err := parseTangentWCS(makeWCS(30, 35))
	if err != nil {
		t.Fatal(err)
	}
	for _, coord := range [][2]float64{{0, 0}, {10, 20}, {29.25, 35.18}, {50, 60}} {
		ra, dec, ok := w.pixelToWorld(coord[0], coord[1])
		if !ok {
			t.Fatal("forward projection failed")
		}
		x, y, ok := w.worldToPixel(ra, dec)
		if !ok {
			t.Fatal("inverse projection failed")
		}
		if math.Abs(x-coord[0]) > 1e-5 || math.Abs(y-coord[1]) > 1e-5 {
			t.Fatalf("round trip: %v => %.8f,%.8f", coord, x, y)
		}
	}
}
func TestReprojectSIPRoundTrip(t *testing.T) {
	h := makeWCS(20, 20)
	h["CTYPE1"] = "'RA---TAN-SIP'"
	h["CTYPE2"] = "'DEC--TAN-SIP'"
	h["A_ORDER"] = "3"
	h["B_ORDER"] = "3"
	h["A_2_0"] = "0.000005"
	h["A_1_1"] = "0.000002"
	h["B_0_2"] = "-0.000003"
	w, err := parseTangentWCS(h)
	if err != nil {
		t.Fatal(err)
	}
	for _, coord := range [][2]float64{{2, 4}, {10, 10}, {45, 30}} {
		ra, dec, ok := w.pixelToWorld(coord[0], coord[1])
		if !ok {
			t.Fatal("SIP forward failed")
		}
		x, y, ok := w.worldToPixel(ra, dec)
		if !ok || math.Abs(x-coord[0]) > 1e-4 || math.Abs(y-coord[1]) > 1e-4 {
			t.Fatalf("SIP roundtrip %v -> %.7f,%.7f ok=%v", coord, x, y, ok)
		}
	}
}
func TestReprojectShiftedAndDifferentSize(t *testing.T) {
	w, h := 12, 12
	src := make([]float64, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			src[y*w+x] = float64(100 + y*20 + x)
		}
	}
	refWCS := makeWCS(4, 4)
	srcWCS := makeWCS(5, 4) // same sky is one source pixel rightward
	loaded := []loadedBand{
		{choice: fileChoice{Filter: "F770W"}, wcs: refWCS, band: Band{Filter: "F770W", Width: 9, Height: 10, Pixels: makeConstant(9*10, 20)}},
		{choice: fileChoice{Filter: "F1130W"}, wcs: srcWCS, band: Band{Filter: "F1130W", Width: w, Height: h, Pixels: src}},
	}
	selected, skipped, rep, err := alignByWCS(loaded, "F770W")
	if err != nil {
		t.Fatal(err)
	}
	if len(skipped) != 0 || len(selected) != 2 {
		t.Fatalf("selected=%d skipped=%v", len(selected), skipped)
	}
	idx := 3*9 + 2
	want := src[3*12+3] // xref=2 maps xsrc=3
	got := selected[1].band.Pixels[idx]
	if math.Abs(got-want) > 1e-5 {
		t.Fatalf("wrong reprojection %.8f want %.8f", got, want)
	}
	if rep.Coverage["F1130W"] <= 0.9 {
		t.Fatalf("expected high overlap: %+v", rep)
	}
}
func TestReprojectNoOverlap(t *testing.T) {
	a := makeWCS(3, 3)
	b := makeWCS(3, 3)
	b["CRVAL1"] = "190.25"
	loaded := []loadedBand{
		{choice: fileChoice{Filter: "F770W"}, wcs: a, band: Band{Filter: "F770W", Width: 8, Height: 8, Pixels: makeConstant(64, 1)}},
		{choice: fileChoice{Filter: "F1130W"}, wcs: b, band: Band{Filter: "F1130W", Width: 8, Height: 8, Pixels: makeConstant(64, 2)}},
	}
	s, skipped, _, err := alignByWCS(loaded, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(s) != 1 || len(skipped) != 1 || !strings.Contains(skipped[0].Reason, "overlap") {
		t.Fatalf("unexpected selection: %d %v", len(s), skipped)
	}
}
func TestReprojectRejectOtherProjection(t *testing.T) {
	wcs := makeWCS(4, 4)
	wcs["CTYPE1"] = "'RA---AIT'"
	if _, err := parseTangentWCS(wcs); err == nil {
		t.Fatal("unsupported projection accepted")
	}
}
func TestResampleBilinearMask(t *testing.T) {
	b := Band{Width: 2, Height: 2, Pixels: []float64{10, 20, 30, 40}}
	v, ok := resampleBilinear(b, 0.5, 0.5, false)
	if !ok || math.Abs(v-25) > 1e-12 {
		t.Fatalf("bilinear sample %.5f ok=%v", v, ok)
	}
	b.Pixels[0] = math.NaN()
	if _, ok := resampleBilinear(b, 0.5, 0.5, false); ok {
		t.Fatal("invalid pixel interpolated")
	}
}
func makeConstant(n int, value float64) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = value
	}
	return out
}
