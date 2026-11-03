package presetflow

import (
	"strings"
	"testing"

	"github.com/PeepFrog/datastsciparser/internal/renderflow"
)

func TestProfilesAreAvailable(t *testing.T) {
	got := Profiles()
	if len(got) != 10 {
		t.Fatalf("wanted 10 profiles, got %d", len(got))
	}
	for _, item := range got {
		p, err := Lookup(item.Name)
		if err != nil {
			t.Fatalf("lookup %s: %v", item.Name, err)
		}
		if p.Name != item.Name || !p.SaveStats {
			t.Fatalf("invalid profile %s: %+v", item.Name, p)
		}
		if err := validate(p); err != nil {
			t.Fatalf("invalid built-in profile %s: %v", item.Name, err)
		}
	}
}

func TestResolveProfileNoOverrides(t *testing.T) {
	// CLI default differs from the balanced profile, but must not overwrite it.
	defaults := renderflow.Preset{Name: "default_v1", Mode: "sqrt", RGain: 1, GGain: 1, BGain: 1.10}
	p, err := Resolve("jwst_balanced_v1", defaults, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "jwst_balanced_v1" || !p.AutoWB || p.GreenSuppress != 0.35 || p.BGain != 1.0 {
		t.Fatalf("profile values overwritten with CLI defaults: %+v", p)
	}
}

func TestManualValuesAreBackwardCompatible(t *testing.T) {
	manual := renderflow.Preset{Name: "old", Mode: "linear", BGain: 1.15, GreenSuppress: 0.45}
	got, err := Resolve("", manual, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got != manual {
		t.Fatalf("manual settings changed: %+v", got)
	}
}

func TestExplicitFlagsOverrideProfile(t *testing.T) {
	manual := renderflow.Preset{
		Name: "custom", Mode: "asinh", RGain: 0.7, GGain: 0.8, BGain: 1.2,
		AutoWB: false, GreenSuppress: 0, SaveStats: false,
	}
	explicit := map[string]bool{
		"preset-name": true, "mode": true, "b-gain": true,
		"auto-wb": true, "green-suppress": true, "save-stats": true,
	}
	p, err := Resolve("jwst_balanced_v1", manual, explicit)
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "custom" || p.Mode != "asinh" || p.BGain != 1.2 || p.RGain != 1 || p.GGain != 1 || p.AutoWB || p.GreenSuppress != 0 || p.SaveStats {
		t.Fatalf("explicit overrides failed: %+v", p)
	}
}

func TestInvalidProfileAndOverride(t *testing.T) {
	if _, err := Lookup("unknown"); err == nil || !strings.Contains(err.Error(), "available") {
		t.Fatalf("expected helpful unknown profile error, got %v", err)
	}
	p := renderflow.Preset{GHigh: 20, GLow: 21}
	if _, err := Resolve("jwst_balanced_v1", p, map[string]bool{"g-low": true, "g-high": true}); err == nil {
		t.Fatal("expected invalid percentile range error")
	}
}

func TestProfilesListIsCopied(t *testing.T) {
	list := Profiles()
	list[0].Name = "mutated"
	if Profiles()[0].Name == "mutated" {
		t.Fatal("profiles catalog was mutated")
	}
}

func TestAutoStretchProfileAndOverrides(t *testing.T) {
	p, err := Lookup("jwst_auto_v1")
	if err != nil {
		t.Fatal(err)
	}
	if !p.AutoStretch || p.AutoStretchTarget != 0.4 || !p.AutoWB {
		t.Fatalf("bad auto profile: %+v", p)
	}
	manual := renderflow.Preset{AutoStretch: false, AutoStretchTarget: 0.55}
	p, err = Resolve("jwst_auto_v1", manual, map[string]bool{"auto-stretch": true, "auto-stretch-target": true})
	if err != nil {
		t.Fatal(err)
	}
	if p.AutoStretch || p.AutoStretchTarget != 0.55 {
		t.Fatalf("explicit overrides ignored: %+v", p)
	}
	manual = renderflow.Preset{AutoStretch: true, AutoStretchTarget: 1.2}
	if _, err = Resolve("jwst_auto_v1", manual, map[string]bool{"auto-stretch": true, "auto-stretch-target": true}); err == nil {
		t.Fatal("expected invalid auto stretch target")
	}
}

func TestBackgroundProfileAndOverrides(t *testing.T) {
	p, err := Lookup("jwst_auto_bg_v1")
	if err != nil {
		t.Fatal(err)
	}
	if !p.BackgroundNeutralize || p.BackgroundStrength != 0.70 || !p.AutoStretch || !p.SaveStats {
		t.Fatalf("unexpected profile values: %+v", p)
	}
	manual := renderflow.Preset{BackgroundNeutralize: false, BackgroundStrength: 0.3}
	p, err = Resolve("jwst_auto_bg_v1", manual, map[string]bool{"background-neutralize": true, "background-strength": true})
	if err != nil {
		t.Fatal(err)
	}
	if p.BackgroundNeutralize || p.BackgroundStrength != 0.3 {
		t.Fatalf("expected explicit background overrides: %+v", p)
	}
	manual.BackgroundStrength = 1.3
	if _, err := Resolve("jwst_auto_bg_v1", manual, map[string]bool{"background-strength": true}); err == nil {
		t.Fatal("expected validation failure")
	}
}

func TestStarsProfileAndOverrides(t *testing.T) {
	p, err := Lookup("jwst_auto_stars_v1")
	if err != nil {
		t.Fatal(err)
	}
	if !p.StarPreserve || !p.AutoStretch || p.BackgroundNeutralize || p.StarStrength != 0.85 {
		t.Fatalf("bad star profile: %+v", p)
	}
	manual := renderflow.Preset{StarPreserve: false, StarStrength: 0.5}
	p, err = Resolve("jwst_auto_stars_v1", manual, map[string]bool{"star-preserve": true, "star-strength": true})
	if err != nil || p.StarPreserve || p.StarStrength != 0.5 {
		t.Fatalf("expected explicit stellar overrides, got %+v, %v", p, err)
	}
	manual.StarStrength = 1.1
	if _, err := Resolve("jwst_auto_stars_v1", manual, map[string]bool{"star-strength": true}); err == nil {
		t.Fatal("expected invalid stellar strength error")
	}
}

func TestEnableStarsOnExistingProfile(t *testing.T) {
	manual := renderflow.Preset{StarPreserve: true, StarStrength: 0.85}
	p, err := Resolve("jwst_auto_v1", manual, map[string]bool{"star-preserve": true})
	if err != nil || !p.StarPreserve || p.StarStrength != 0.85 {
		t.Fatalf("existing profile cannot enable stars with flag: %+v %v", p, err)
	}
}

func TestBlackPointProfileAndOverrides(t *testing.T) {
	p, err := Lookup("jwst_auto_contrast_v1")
	if err != nil {
		t.Fatal(err)
	}
	if p.BlackPoint != 0.06 || p.ShadowContrast != 1.25 || !p.AutoStretch || p.BackgroundNeutralize {
		t.Fatalf("wrong contrast profile: %+v", p)
	}
	manual := renderflow.Preset{BlackPoint: 0.12, ShadowContrast: 1.6}
	p, err = Resolve("jwst_auto_contrast_v1", manual, map[string]bool{"black-point": true, "shadow-contrast": true})
	if err != nil || p.BlackPoint != 0.12 || p.ShadowContrast != 1.6 {
		t.Fatalf("override failed: %+v %v", p, err)
	}
	manual.BlackPoint = -0.1
	if _, err = Resolve("jwst_auto_contrast_v1", manual, map[string]bool{"black-point": true}); err == nil {
		t.Fatal("invalid black point accepted")
	}
	manual.BlackPoint = 0.1
	manual.ShadowContrast = 5
	if _, err = Resolve("jwst_auto_contrast_v1", manual, map[string]bool{"shadow-contrast": true}); err == nil {
		t.Fatal("invalid contrast accepted")
	}
}

func TestDestripeProfileAndOverrides(t *testing.T) {
	p, err := Lookup("jwst_auto_destripe_v1")
	if err != nil || !p.Destripe || !p.AutoStretch || p.DestripeStrength != 0.75 || p.DestripeAxis != "columns" || p.DestripeWindow != 61 {
		t.Fatalf("wrong destripe profile: %+v %v", p, err)
	}
	manual := renderflow.Preset{Destripe: true, DestripeStrength: 0.33, DestripeAxis: "both", DestripeWindow: 41}
	p, err = Resolve("jwst_auto_destripe_v1", manual, map[string]bool{
		"destripe-strength": true, "destripe-axis": true, "destripe-window": true,
	})
	if err != nil || p.DestripeStrength != 0.33 || p.DestripeAxis != "both" || p.DestripeWindow != 41 {
		t.Fatalf("destripe overrides failed: %+v %v", p, err)
	}
	manual.DestripeWindow = 40
	if _, err := Resolve("jwst_auto_destripe_v1", manual, map[string]bool{"destripe-window": true}); err == nil {
		t.Fatal("even destripe window should fail")
	}
	manual.DestripeWindow = 41
	manual.DestripeAxis = "diagonal"
	if _, err := Resolve("jwst_auto_destripe_v1", manual, map[string]bool{"destripe-axis": true}); err == nil {
		t.Fatal("unsupported axis should fail")
	}
	p, err = Resolve("jwst_auto_destripe_v1", renderflow.Preset{Destripe: false}, map[string]bool{"destripe": true})
	if err != nil || p.Destripe {
		t.Fatalf("cannot disable destriping: %+v %v", p, err)
	}
}

func TestRowColProfileOverrides(t *testing.T) {
	p, err := Lookup("jwst_auto_rowcol_v1")
	if err != nil || !p.RowColCorrect || !p.Destripe || p.RowColAxis != "columns" || p.RowColWindow != 101 || p.RowColStrength != 0.60 {
		t.Fatalf("unexpected new profile: %+v %v", p, err)
	}
	manual := renderflow.Preset{RowColCorrect: false, RowColStrength: 0.3, RowColWindow: 61, RowColAxis: "rows", RowColPercentile: 35}
	overrides := map[string]bool{"rowcol-correct": true, "rowcol-strength": true, "rowcol-window": true, "rowcol-axis": true, "rowcol-percentile": true}
	p, err = Resolve("jwst_auto_rowcol_v1", manual, overrides)
	if err != nil || p.RowColCorrect || p.RowColStrength != 0.3 || p.RowColAxis != "rows" || p.RowColWindow != 61 || p.RowColPercentile != 35 {
		t.Fatalf("overrides failed %+v %v", p, err)
	}
	manual.RowColWindow = 42
	if _, err = Resolve("jwst_auto_rowcol_v1", manual, overrides); err == nil {
		t.Fatal("invalid window accepted")
	}
}

func TestDenoiseProfileAndOverrides(t *testing.T) {
	p, err := Lookup("jwst_auto_denoise_v1")
	if err != nil || !p.Denoise || !p.Destripe || p.RowColCorrect || p.DenoiseRadius != 2 || p.DenoiseStrength != 0.55 {
		t.Fatalf("invalid denoise profile: %+v %v", p, err)
	}
	manual := renderflow.Preset{Denoise: false, DenoiseStrength: 0.25, DenoiseChroma: 0.6, DenoiseRadius: 1}
	overrides := map[string]bool{"denoise": true, "denoise-strength": true, "denoise-chroma": true, "denoise-radius": true}
	p, err = Resolve("jwst_auto_denoise_v1", manual, overrides)
	if err != nil || p.Denoise || p.DenoiseStrength != 0.25 || p.DenoiseChroma != 0.6 || p.DenoiseRadius != 1 {
		t.Fatalf("overrides failed %+v %v", p, err)
	}
	manual.DenoiseRadius = 6
	if _, err = Resolve("jwst_auto_denoise_v1", manual, overrides); err == nil {
		t.Fatal("invalid radius accepted")
	}
}

func TestDenoiseEnableOnLegacyAutoProfile(t *testing.T) {
	manual := renderflow.Preset{Denoise: true, DenoiseStrength: 0.55, DenoiseRadius: 2, DenoiseChroma: 0.85}
	p, err := Resolve("jwst_auto_v1", manual, map[string]bool{"denoise": true})
	if err != nil || !p.Denoise || p.DenoiseStrength != 0.55 || p.DenoiseRadius != 2 || p.DenoiseChroma != 0.85 {
		t.Fatalf("-denoise on existing auto profile did not work: %+v, %v", p, err)
	}
}
