// Command multiple_filters is an experimental CLI using the shared multi-filter engine.
package main

import (
	"flag"
	"log"

	"github.com/PeepFrog/datastsciparser/internal/multifilter"
)

func main() {
	o := multifilter.DefaultOptions()
	flag.StringVar(&o.Source, "source", o.Source, "catalog source (JWST only)")
	flag.StringVar(&o.Target, "target", "", "exact catalog target")
	flag.StringVar(&o.Observation, "observation", "", "override observation family")
	flag.StringVar(&o.OutputDir, "out", o.OutputDir, "output directory")
	flag.StringVar(&o.Name, "name", o.Name, "output suffix")
	flag.StringVar(&o.Mix.Mode, "mode", o.Mix.Mode, "grouped or luminance_rgb")
	flag.StringVar(&o.Mix.Stretch, "stretch", o.Mix.Stretch, "linear, sqrt, asinh")
	flag.StringVar(&o.Geometry, "geometry", o.Geometry, "strict, reproject, or size (unsafe)")
	flag.StringVar(&o.ReferenceFilter, "reference-filter", "", "reference WCS filter")
	var r, g, b string
	flag.StringVar(&r, "red-filters", "", "manual red filters (comma-separated)")
	flag.StringVar(&g, "green-filters", "", "manual green filters")
	flag.StringVar(&b, "blue-filters", "", "manual blue filters")
	flag.Float64Var(&o.Mix.RGain, "r-gain", o.Mix.RGain, "red gain")
	flag.Float64Var(&o.Mix.GGain, "g-gain", o.Mix.GGain, "green gain")
	flag.Float64Var(&o.Mix.BGain, "b-gain", o.Mix.BGain, "blue gain")
	flag.Float64Var(&o.Mix.BlackPoint, "black-point", o.Mix.BlackPoint, "black point")
	flag.Float64Var(&o.Mix.LuminanceStrength, "luminance-strength", o.Mix.LuminanceStrength, "luminance injection")
	flag.BoolVar(&o.Mix.AutoWB, "auto-wb", o.Mix.AutoWB, "automatic white balance")
	flag.BoolVar(&o.ListFilters, "list-filters", false, "show observation filters and exit")
	flag.Parse()
	o.Mix.Groups = [3][]string{multifilter.ParseCSV(r), multifilter.ParseCSV(g), multifilter.ParseCSV(b)}
	if err := multifilter.Run(o); err != nil {
		log.Fatal(err)
	}
}
