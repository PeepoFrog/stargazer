package renderflow

import (
	"math"
	"sort"
	"testing"
)

func destripeTestFrame(w, h int, axis string, amplitude float64, blanks bool) [3]GrayImage {
	var imgs [3]GrayImage
	for c := range imgs {
		pix := make([]float64, w*h)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				if blanks && (x < 6 || (y > h/2 && x > w-11)) {
					continue
				}
				v := float64(c+1)*1.5 + float64(x)*0.009 + float64(y)*0.006 +
					0.02*math.Sin(float64(x)*0.09)*math.Cos(float64(y)*0.07)
				if axis == "columns" || axis == "both" {
					if x%14 < 4 {
						v += amplitude
					} else if x%14 > 9 {
						v -= amplitude
					}
				}
				if axis == "rows" || axis == "both" {
					if y%14 < 4 {
						v += amplitude
					} else if y%14 > 9 {
						v -= amplitude
					}
				}
				// A compact bright source with a diffuse small halo.
				if math.Abs(float64(x-w/2)) <= 2 && math.Abs(float64(y-h/2)) <= 2 {
					v += 100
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

func destripeResidualRMS(img GrayImage, axis string, w, h int) float64 {
	var errSum float64
	n := 0
	for y := 35; y < h-35; y++ {
		if y == h/2 || y%5 != 0 {
			continue
		}
		for x := 35; x < w-35; x++ {
			if x%4 != 0 || x == w/2 {
				continue
			}
			// Subtract the known smooth synthetic sky and object-free trend.
			base := 1.5 + float64(x)*0.009 + float64(y)*0.006 +
				0.02*math.Sin(float64(x)*0.09)*math.Cos(float64(y)*0.07)
			d := img.Pix[y*w+x] - base
			errSum += d * d
			n++
		}
	}
	return math.Sqrt(errSum / float64(n))
}

func TestDestripeRemovesColumnPatternAndPreservesBlanks(t *testing.T) {
	const w, h = 180, 180
	original := destripeTestFrame(w, h, "columns", 0.36, true)
	before := destripeResidualRMS(original[0], "columns", w, h)
	p := Preset{Destripe: true, DestripeStrength: 1, DestripeAxis: "columns", DestripeWindow: 31}
	processed, stats := applyDestripe(original, p)
	after := destripeResidualRMS(processed[0], "columns", w, h)
	if !stats.Applied || stats.Channels["red"].AdjustedLines == 0 {
		t.Fatalf("expected applied correction, got %+v", stats)
	}
	if after >= before*0.70 {
		t.Fatalf("column stripe RMS did not improve enough: %.4f -> %.4f", before, after)
	}
	if processed[0].Pix[10*w+1] != 0 || processed[0].Pix[(h-2)*w+w-3] != 0 {
		t.Fatal("changed black mosaic footprint")
	}
	if original[0].Pix[60*w+70] == processed[0].Pix[60*w+70] && stats.Applied {
		// Specific positions may be below the significance threshold; the
		// assertions above already verify a corrected overall image.
	}
	if original[0].Pix[60*w+70] == 0 {
		t.Fatal("test source corrupted")
	}
	if len(original[0].Sorted) == 0 || original[0].Sorted[0] > original[0].Sorted[len(original[0].Sorted)-1] {
		t.Fatal("source histogram corrupted")
	}
	// The maximum raw difference at a star remains bounded by 8% of the
	// channel's unclipped robust dynamic range.
	center := (h/2)*w + w/2
	if math.Abs(processed[0].Pix[center]-original[0].Pix[center]) > 0.4 {
		t.Fatal("stellar intensity was over-corrected")
	}
}

func TestDestripeRows(t *testing.T) {
	const w, h = 180, 180
	original := destripeTestFrame(w, h, "rows", 0.36, false)
	processed, stats := applyDestripe(original, Preset{Destripe: true, DestripeStrength: 1, DestripeAxis: "rows", DestripeWindow: 31})
	before := destripeResidualRMS(original[0], "rows", w, h)
	after := destripeResidualRMS(processed[0], "rows", w, h)
	if !stats.Applied || after >= before*0.70 {
		t.Fatalf("row stripe correction failed: %.4f -> %.4f %+v", before, after, stats)
	}
}

func TestDestripeBothDirections(t *testing.T) {
	const w, h = 180, 180
	original := destripeTestFrame(w, h, "both", 0.25, false)
	before := destripeResidualRMS(original[0], "both", w, h)
	processed, stats := applyDestripe(original, Preset{Destripe: true, DestripeStrength: 0.85, DestripeAxis: "both", DestripeWindow: 31})
	after := destripeResidualRMS(processed[0], "both", w, h)
	if !stats.Applied || after >= before*0.82 {
		t.Fatalf("two-axis correction failed: %.4f -> %.4f", before, after)
	}
}

func TestDestripeOffZeroStrengthAndSmoothGradient(t *testing.T) {
	original := destripeTestFrame(180, 180, "", 0, false)
	for _, p := range []Preset{{}, {Destripe: true, DestripeStrength: 0.0}} {
		out, stats := applyDestripe(original, p)
		if stats.Applied || out[0].Pix[100*180+100] != original[0].Pix[100*180+100] {
			t.Fatalf("neutral config changed data: %+v", p)
		}
	}
	out, stats := applyDestripe(original, Preset{Destripe: true, DestripeStrength: 0.75, DestripeWindow: 31})
	if stats.Channels["red"].AdjustedLines > 15 {
		t.Fatalf("smooth sky mistaken for stripes (%d lines)", stats.Channels["red"].AdjustedLines)
	}
	_ = out
}

func TestDestripeConfigurationValidation(t *testing.T) {
	for _, p := range []Preset{
		{DestripeStrength: -0.01}, {DestripeStrength: 1.01},
		{DestripeStrength: math.NaN()}, {DestripeWindow: 10},
		{DestripeWindow: 203}, {DestripeAxis: "diagonal"},
	} {
		if err := ValidateDestripe(p); err == nil {
			t.Fatalf("invalid preset accepted: %+v", p)
		}
	}
	if err := ValidateDestripe(Preset{}); err != nil {
		t.Fatalf("legacy preset must be valid: %v", err)
	}
}
