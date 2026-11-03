package renderflow

import (
	"math"
	"sort"
	"testing"
)

func rowColTestFrame(w, h int, axis string) [3]GrayImage {
	var imgs [3]GrayImage
	for c := range imgs {
		pix := make([]float64, w*h)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				if x < 9 || (y > h*3/4 && x > w-14) {
					continue
				}
				v := 10 + float64(c)*3 + 0.012*math.Sin(float64(x)*0.79+float64(y)*1.63)
				if axis == "columns" || axis == "both" {
					v += 0.52 * math.Sin(float64(x)*2*math.Pi/float64(w)*1.1)
				}
				if axis == "rows" || axis == "both" {
					v += 0.44 * math.Cos(float64(y)*2*math.Pi/float64(h)*1.1)
				}
				if math.Abs(float64(x-w/2)) < 3 && math.Abs(float64(y-h/2)) < 3 {
					v += 12
				}
				pix[y*w+x] = v
			}
		}
		sorted := append([]float64(nil), pix...)
		sort.Float64s(sorted)
		imgs[c] = GrayImage{W: w, H: h, Pix: pix, Sorted: sorted}
	}
	return imgs
}

func rowColRMS(img GrayImage, w, h int) float64 {
	var sum float64
	n := 0
	for y := 30; y < h-30; y += 4 {
		for x := 30; x < w-30; x += 4 {
			if math.Abs(float64(x-w/2)) < 5 && math.Abs(float64(y-h/2)) < 5 {
				continue
			}
			d := img.Pix[y*w+x] - 10 - 0.012*math.Sin(float64(x)*0.79+float64(y)*1.63)
			sum += d * d
			n++
		}
	}
	return math.Sqrt(sum / float64(n))
}

func TestRowColBroadColumnGradient(t *testing.T) {
	const w, h = 260, 240
	images := rowColTestFrame(w, h, "columns")
	before := rowColRMS(images[0], w, h)
	p := Preset{RowColCorrect: true, RowColStrength: 1, RowColAxis: "columns", RowColWindow: 61, RowColPercentile: 25}
	got, stats := applyRowColumnBackground(images, p)
	after := rowColRMS(got[0], w, h)
	if !stats.Applied || stats.Channels["red"].AdjustedLines < 30 || !(after < before*0.75) {
		t.Fatalf("broad columns unchanged: %.5f -> %.5f %+v", before, after, stats)
	}
	if got[0].Pix[50*w+3] != 0 || got[0].Pix[(h-2)*w+w-2] != 0 {
		t.Fatal("blank footprint changed")
	}
	center := (h/2)*w + w/2
	// Additive correction of bright-source pixels should be small, leaving flux contrast intact.
	if math.Abs((got[0].Pix[center]-got[0].Pix[center-6])-(images[0].Pix[center]-images[0].Pix[center-6])) > 0.25 {
		t.Fatal("bright-source contrast changed excessively")
	}
	if images[0].Pix[50*w+100] == got[0].Pix[50*w+100] {
		t.Fatal("raw pixels not corrected")
	}
}

func TestRowColBroadRowGradient(t *testing.T) {
	const w, h = 260, 240
	images := rowColTestFrame(w, h, "rows")
	before := rowColRMS(images[0], w, h)
	got, stats := applyRowColumnBackground(images, Preset{RowColCorrect: true, RowColStrength: 1, RowColAxis: "rows", RowColWindow: 61})
	after := rowColRMS(got[0], w, h)
	if !stats.Applied || !(after < before*0.75) {
		t.Fatalf("broad rows unchanged: %.5f -> %.5f %+v", before, after, stats)
	}
}

func TestRowColBothDirections(t *testing.T) {
	const w, h = 260, 240
	images := rowColTestFrame(w, h, "both")
	before := rowColRMS(images[0], w, h)
	got, stats := applyRowColumnBackground(images, Preset{RowColCorrect: true, RowColStrength: 1, RowColAxis: "both", RowColWindow: 61})
	after := rowColRMS(got[0], w, h)
	if !stats.Applied || !(after < before*0.75) {
		t.Fatalf("both directions: %.5f -> %.5f %+v", before, after, stats)
	}
}

func TestRowColDisabledZeroStrengthAndFlat(t *testing.T) {
	images := rowColTestFrame(150, 140, "columns")
	for _, p := range []Preset{{}, {RowColCorrect: true, RowColStrength: 0, RowColWindow: 31}} {
		got, stats := applyRowColumnBackground(images, p)
		if stats.Applied || got[0].Pix[30*150+30] != images[0].Pix[30*150+30] {
			t.Fatalf("disabled changed data %+v", stats)
		}
	}
	flat := rowColTestFrame(150, 140, "")
	got, stats := applyRowColumnBackground(flat, Preset{RowColCorrect: true, RowColStrength: 1, RowColAxis: "columns", RowColWindow: 31})
	if stats.Channels["red"].MaxCorrectionRaw > 0.02 {
		t.Fatalf("flat field overcorrected: %+v", stats.Channels["red"])
	}
	if math.Abs(got[0].Pix[70*150+55]-flat[0].Pix[70*150+55]) > 0.02 {
		t.Fatal("flat image changed excessively")
	}
}

func TestRowColValidation(t *testing.T) {
	for _, p := range []Preset{
		{RowColStrength: -0.1}, {RowColStrength: 1.1}, {RowColStrength: math.NaN()},
		{RowColWindow: 20}, {RowColWindow: 503}, {RowColAxis: "diagonal"},
		{RowColPercentile: 4}, {RowColPercentile: 46},
	} {
		if err := ValidateRowCol(p); err == nil {
			t.Fatalf("invalid preset accepted: %+v", p)
		}
	}
	if err := ValidateRowCol(Preset{}); err != nil {
		t.Fatal(err)
	}
}
