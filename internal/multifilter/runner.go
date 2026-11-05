package multifilter

// The same multi-band renderer is shared by the production rendercandidate CLI
// and the experimental multiple_filters CLI. No FITS source file is modified.
import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/PeepFrog/datastsciparser/internal/catalogdb"
	"github.com/PeepFrog/datastsciparser/internal/downloader"
	"github.com/PeepFrog/datastsciparser/internal/outputlayout"
	"github.com/PeepFrog/datastsciparser/internal/renderflow"
	"github.com/PeepFrog/datastsciparser/internal/userdatapath"
)

type loadedBand struct {
	choice fileChoice
	band   Band
	wcs    map[string]string
	path   string
}
type skippedFilter struct {
	Filter string `json:"filter"`
	Reason string `json:"reason"`
}

// Options drives an opt-in multi-filter render from a single catalog observation.
// Name determines the output filename suffix; files are cached in the usual FITS directory.
type Options struct {
	Target, Source, Observation, OutputDir, Name, Geometry, ReferenceFilter string
	ListFilters                                                             bool
	SaveStats                                                               bool
	Mix                                                                     MixOptions
}

func DefaultOptions() Options {
	return Options{Source: "jwst", OutputDir: "./cli_output", Name: "multi_grouped_v1", Geometry: "strict",
		Mix: MixOptions{Mode: "grouped", Stretch: "sqrt", BlackPoint: 0.02, AutoWB: true,
			LuminanceStrength: 0.7, RGain: 1, GGain: 1, BGain: 1}}
}

// Run loads matching MIRI i2d products, aligns their celestial WCS, and writes PNG+JSON.
func Run(o Options) error {
	if strings.ToLower(strings.TrimSpace(o.Source)) != "jwst" {
		return errors.New("multiple_filters currently supports only -source jwst")
	}
	if strings.TrimSpace(o.Target) == "" {
		return errors.New("-target is required")
	}
	if o.Geometry != "strict" && o.Geometry != "size" && o.Geometry != "reproject" {
		return errors.New("-geometry must be strict, reproject, or size")
	}
	if o.Geometry == "size" {
		log.Print("WARNING: -geometry size checks dimensions only; images may have different sky coordinates. Use for visual experimentation only.")
	}
	mixOpts := o.Mix
	if err := validateMixOptions(mixOpts); err != nil {
		return err
	}
	dbPath, err := userdatapath.CatalogDBPath("jwst")
	if err != nil {
		return err
	}
	store, err := catalogdb.Open(dbPath)
	if err != nil {
		return err
	}
	defer store.Close()
	rec, ok, err := store.GetCandidate("jwst", o.Target)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("candidate %q absent; try `go run ./cmd/query -source jwst -q %q`", o.Target, o.Target)
	}
	family := strings.ToLower(strings.TrimSpace(rec.ObservationID))
	if o.Observation != "" {
		family = strings.ToLower(strings.TrimSpace(o.Observation))
	}
	rawRows, err := store.LoadRawRowsForTarget("jwst", rec.TargetName)
	if err != nil {
		return err
	}
	choices := findObservationFilters(rawRows, family)
	if len(choices) == 0 {
		return fmt.Errorf("no MIRI i2d FITS rows found for target=%q observation=%q", rec.TargetName, family)
	}
	log.Printf("target=%s observation=%s catalog_filters=%d", rec.TargetName, family, len(choices))
	for _, choice := range choices {
		log.Printf("  %7s  %5.1fµm  %s", choice.Filter, choice.Wavelength, choice.URI)
	}
	if o.ListFilters {
		return nil
	}

	layout := outputlayout.Build(o.OutputDir, "jwst", rec.TargetName, o.Name)
	if err := os.MkdirAll(layout.FitsDir, 0o755); err != nil {
		return err
	}
	client := &http.Client{Timeout: 25 * time.Minute}
	var loaded []loadedBand
	var skipped []skippedFilter
	for _, choice := range choices {
		filePath := filepath.Join(layout.FitsDir, path.Base(choice.URI))
		if !existsNonempty(filePath) {
			log.Printf("downloading %s -> %s", choice.Filter, filePath)
			if err := downloader.DownloadByDataURI(client, choice.URI, filePath, choice.Filter); err != nil {
				skipped = append(skipped, skippedFilter{choice.Filter, "download: " + err.Error()})
				continue
			}
		} else {
			log.Printf("cached %s: %s", choice.Filter, filePath)
		}
		gray, err := renderflow.ReadFirst2DImage(filePath)
		if err != nil {
			skipped = append(skipped, skippedFilter{choice.Filter, "read FITS: " + err.Error()})
			continue
		}
		wcs, err := readImageWCS(filePath)
		if err != nil {
			skipped = append(skipped, skippedFilter{choice.Filter, "read FITS WCS: " + err.Error()})
			continue
		}
		loaded = append(loaded, loadedBand{choice: choice, path: filePath, wcs: wcs,
			band: Band{Filter: choice.Filter, Wavelength: choice.Wavelength, Width: gray.W, Height: gray.H, Pixels: gray.Pix}})
	}
	if len(loaded) < 3 {
		return fmt.Errorf("only %d usable FITS files after loading; require >=3 (skipped=%v)", len(loaded), skipped)
	}

	var selected []loadedBand
	var geometrySkipped []skippedFilter
	var geometryReport any
	if o.Geometry == "reproject" {
		var reproj reprojectionReport
		selected, geometrySkipped, reproj, err = alignByWCS(loaded, o.ReferenceFilter)
		geometryReport = reproj
		if err == nil {
			log.Printf("reprojection reference=%s grid=%s", reproj.Reference, reproj.ReferenceGrid)
		}
	} else {
		selected, geometrySkipped, err = selectGeometryGroup(loaded, o.Geometry, strings.ToUpper(strings.TrimSpace(o.ReferenceFilter)))
	}
	if err != nil {
		return err
	}
	skipped = append(skipped, geometrySkipped...)
	for _, skip := range geometrySkipped {
		log.Printf("skipped %-8s %s", skip.Filter, skip.Reason)
	}
	if len(selected) < 3 {
		return fmt.Errorf("only %d usable aligned filters (need >=3); inspect WCS skip reasons above", len(selected))
	}
	bands := make([]Band, len(selected))
	selectedFiles := make(map[string]string, len(selected))
	for i, b := range selected {
		bands[i] = b.band
		selectedFiles[b.choice.Filter] = b.path
	}
	img, summary, err := composite(bands, mixOpts)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(layout.RenderDir, 0o755); err != nil {
		return err
	}
	outputPNG := filepath.Join(layout.RenderDir, layout.BaseName+"_"+outputlayout.SafeFileName(o.Name)+".png")
	outputJSON := strings.TrimSuffix(outputPNG, ".png") + "_metadata.json"
	if err := writePNG(outputPNG, img); err != nil {
		return err
	}
	meta := map[string]any{
		"target": rec.TargetName, "observation_id": family, "mode": o.Mix.Mode, "geometry": o.Geometry,
		"selection_method": "MIRI i2d per-filter products, same observation family",
		"selected_files":   selectedFiles, "skipped_filters": skipped, "mix": summary, "reprojection": geometryReport,
		"settings": mixOpts, "image_path": outputPNG,
		"caution": "RGB is false color; FITS planes were independently normalized. WCS reprojection is approximate bilinear resampling without PSF matching; size-only geometry does not establish sky alignment.",
	}
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(outputJSON, append(data, '\n'), 0o644); err != nil {
		return err
	}
	if o.SaveStats {
		// Composite-specific statistics: per-filter percentile bounds, WCS coverage
		// and auto-white-balance gains. This differs from the legacy 3-band schema.
		stats := map[string]any{
			"kind":            "multifilter_composite_statistics_v1",
			"mix":             summary,
			"geometry":        o.Geometry,
			"reprojection":    geometryReport,
			"selected_files":  selectedFiles,
			"skipped_filters": skipped,
		}
		statsData, err := json.MarshalIndent(stats, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(layout.StatsPath, append(statsData, '\n'), 0o644); err != nil {
			return err
		}
		log.Printf("saved multi-filter statistics: %s", layout.StatsPath)
	}
	for _, skip := range skipped {
		log.Printf("skipped %-8s %s", skip.Filter, skip.Reason)
	}
	log.Printf("selected filters: red=%v green=%v blue=%v", summary.Groups["red"], summary.Groups["green"], summary.Groups["blue"])
	log.Printf("coverage: RGB=%d full=%d masked=%d", summary.PixelsWithRGB, summary.PixelsWithFullCoverage, summary.PixelsMasked)
	log.Printf("saved PNG: %s", outputPNG)
	log.Printf("saved metadata: %s", outputJSON)
	return nil
}

func selectGeometryGroup(loaded []loadedBand, geometry, reference string) ([]loadedBand, []skippedFilter, error) {
	if len(loaded) == 0 {
		return nil, nil, errors.New("no loaded filters")
	}
	best := -1
	if reference != "" {
		for i, l := range loaded {
			if l.choice.Filter == reference {
				best = i
				break
			}
		}
		if best < 0 {
			return nil, nil, fmt.Errorf("reference filter %s not found in readable FITS products", reference)
		}
	} else {
		bestCount := 0
		for i, a := range loaded {
			count := 0
			for _, b := range loaded {
				if compatibleGeometry(a, b, geometry) {
					count++
				}
			}
			if count > bestCount {
				bestCount = count
				best = i
			}
		}
	}
	if best < 0 {
		return nil, nil, errors.New("unable to select geometry reference")
	}
	ref := loaded[best]
	log.Printf("geometry reference=%s grid=%dx%d mode=%s", ref.choice.Filter, ref.band.Width, ref.band.Height, geometry)
	var selected []loadedBand
	var skipped []skippedFilter
	for _, b := range loaded {
		if ok, reason := compatibleGeometryReason(ref, b, geometry); ok {
			selected = append(selected, b)
		} else {
			skipped = append(skipped, skippedFilter{b.choice.Filter, reason})
		}
	}
	return selected, skipped, nil
}

func compatibleGeometry(a, b loadedBand, mode string) bool {
	ok, _ := compatibleGeometryReason(a, b, mode)
	return ok
}
func compatibleGeometryReason(a, b loadedBand, mode string) (bool, string) {
	if a.band.Width != b.band.Width || a.band.Height != b.band.Height {
		return false, fmt.Sprintf("image shape differs: %dx%d vs %dx%d", a.band.Width, a.band.Height, b.band.Width, b.band.Height)
	}
	if mode == "size" {
		return true, ""
	}
	ok, reason := samePixelGrid(a.wcs, b.wcs)
	return ok, reason
}

func existsNonempty(file string) bool {
	info, err := os.Stat(file)
	return err == nil && info.Mode().IsRegular() && info.Size() > 0
}
func writePNG(file string, img image.Image) error {
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}
