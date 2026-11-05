package main

import (
	"strings"
	"testing"

	"github.com/PeepFrog/datastsciparser/internal/renderflow"
)

func baseTestConfig() multiCLIConfig {
	return multiCLIConfig{
		Source: "jwst", Target: "SN-2024ggi", OutputDir: "./cli_output",
		Mode: "grouped", Geometry: "reproject", Reference: "F770W",
		LuminanceStrength: 0.7, Explicit: map[string]bool{},
		Preset: renderflow.Preset{Name: "default_v1", Mode: "sqrt", RGain: 1, GGain: 1, BGain: 1.1, AutoWB: false, SaveStats: true, ShadowContrast: 1},
	}
}

func TestMultiUsesExperimentDefaults(t *testing.T) {
	cfg := baseTestConfig()
	o, err := makeMultiFilterOptions(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if o.Geometry != "reproject" || o.ReferenceFilter != "F770W" || !o.Mix.AutoWB {
		t.Fatalf("unexpected option %+v", o)
	}
	if o.Mix.RGain != 1 || o.Mix.GGain != 1 || o.Mix.BGain != 1 {
		t.Errorf("experiment gains should all be 1: %+v", o.Mix)
	}
	if o.Mix.BlackPoint != 0.02 || o.Name != "multi_grouped_v1" || !o.SaveStats {
		t.Fatalf("defaults mismatch: %+v", o)
	}
}

func TestMultiManualOverrides(t *testing.T) {
	cfg := baseTestConfig()
	cfg.Mode = "luminance_rgb"
	cfg.Red, cfg.Green, cfg.Blue = "F1500W,F2100W", "F1130W", "F560W,F770W"
	cfg.Explicit["auto-wb"] = true
	cfg.Explicit["b-gain"] = true
	cfg.Explicit["black-point"] = true
	cfg.Explicit["green-suppress"] = true
	cfg.Explicit["preset-name"] = true
	cfg.Preset.Name = "manual_multi"
	cfg.Preset.BGain = 1.2
	cfg.Preset.BlackPoint = 0.05
	cfg.Preset.GreenSuppress = 0.2
	o, err := makeMultiFilterOptions(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if o.Mix.AutoWB || o.Mix.BGain != 1.2 || o.Mix.BlackPoint != 0.05 || o.Mix.GreenSuppress != 0.2 || o.Name != "manual_multi" {
		t.Fatalf("overrides: %+v", o)
	}
	if len(o.Mix.Groups[0]) != 2 || len(o.Mix.Groups[2]) != 2 {
		t.Fatalf("groups: %+v", o.Mix.Groups)
	}
}

func TestMultiRejectUnsupportedProfile(t *testing.T) {
	cfg := baseTestConfig()
	cfg.ProfileName = "jwst_auto_v1"
	cfg.Preset.AutoStretch = true
	_, err := makeMultiFilterOptions(cfg)
	if err == nil || !strings.Contains(err.Error(), "Auto Stretch") {
		t.Fatalf("expected clear failure, got %v", err)
	}
}

func TestMultiRejectLogStretch(t *testing.T) {
	cfg := baseTestConfig()
	cfg.Preset.Mode = "log"
	_, err := makeMultiFilterOptions(cfg)
	if err == nil || !strings.Contains(err.Error(), "-mode") {
		t.Fatalf("bad mode should fail: %v", err)
	}
}

func TestMultiProfileExplicitGains(t *testing.T) {
	cfg := baseTestConfig()
	cfg.ProfileName = "jwst_balanced_v1"
	cfg.Preset.RGain = 1.18
	cfg.Preset.BGain = 0.9
	cfg.Preset.AutoWB = true
	cfg.Preset.GreenSuppress = 0.35
	o, err := makeMultiFilterOptions(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if o.Mix.RGain != 1.18 || o.Mix.BGain != 0.9 || o.Mix.GreenSuppress != 0.35 || !o.Mix.AutoWB {
		t.Fatalf("profile: %+v", o.Mix)
	}
	if o.Name != "multi_jwst_balanced_v1_grouped" {
		t.Errorf("name: %q", o.Name)
	}
}
