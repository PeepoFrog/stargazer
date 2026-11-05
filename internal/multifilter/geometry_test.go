package multifilter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fitsCard(k, v string) string {
	if k == "END" {
		return "END" + strings.Repeat(" ", 77)
	}
	card := k + strings.Repeat(" ", 8-len(k)) + "= " + v
	return card + strings.Repeat(" ", 80-len(card))
}
func fitsHeader(cards ...string) []byte {
	cards = append(cards, fitsCard("END", ""))
	str := strings.Join(cards, "")
	return []byte(str + strings.Repeat(" ", (fitsBlockSize-len(str)%fitsBlockSize)%fitsBlockSize))
}
func TestReadFirst2DHeaderAndGrid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.fits")
	primary := fitsHeader(fitsCard("SIMPLE", "T"), fitsCard("BITPIX", "8"), fitsCard("NAXIS", "0"))
	ext := fitsHeader(fitsCard("XTENSION", "'IMAGE   '"), fitsCard("BITPIX", "-32"), fitsCard("NAXIS", "2"),
		fitsCard("NAXIS1", "5"), fitsCard("NAXIS2", "4"), fitsCard("CTYPE1", "'RA---TAN'"), fitsCard("CTYPE2", "'DEC--TAN'"),
		fitsCard("CRPIX1", "3."), fitsCard("CRPIX2", "2."), fitsCard("CRVAL1", "100.25"), fitsCard("CRVAL2", "12.5"),
		fitsCard("CD1_1", "-2.5E-05"), fitsCard("CD1_2", "0"), fitsCard("CD2_1", "0"), fitsCard("CD2_2", "2.5E-05"))
	if err := os.WriteFile(path, append(primary, ext...), 0o600); err != nil {
		t.Fatal(err)
	}
	hdr, err := readImageWCS(path)
	if err != nil {
		t.Fatal(err)
	}
	if hdr["CRVAL1"] != "100.25" {
		t.Fatalf("wcs parse: %v", hdr)
	}
	if ok, why := samePixelGrid(hdr, hdr); !ok {
		t.Fatal(why)
	}
	hdr2 := make(map[string]string)
	for k, v := range hdr {
		hdr2[k] = v
	}
	hdr2["CRVAL1"] = "100.251"
	if ok, _ := samePixelGrid(hdr, hdr2); ok {
		t.Fatal("offset WCS accepted")
	}
	delete(hdr2, "CRPIX1")
	if ok, _ := samePixelGrid(hdr, hdr2); ok {
		t.Fatal("missing WCS accepted")
	}
}

func TestSourceRows(t *testing.T) {
	rows := []map[string]any{
		{"dataURL": "mast:JWST/product/jw12572-o002_t003_miri_f560w_i2d.fits"},
		{"dataURL": "mast:JWST/product/jw12572-o002_t003_miri_f770w_i2d.fits"},
		{"dataURL": "mast:JWST/product/jw12572-o002_t003_miri_f1130w_i2d.fits"},
		{"dataURL": "mast:JWST/product/jw12572-o002_t003_miri_f770w_cal.fits"},
		{"dataURL": "mast:JWST/product/jw12572-o004_t001_miri_f1500w_i2d.fits"},
	}
	got := findObservationFilters(rows, "jw12572-o002_t003_miri")
	if len(got) != 3 {
		t.Fatalf("expected 3 rows got %v", got)
	}
	if got[0].Filter != "F560W" || got[0].Wavelength != 5.6 {
		t.Fatalf("wrong first filter %+v", got[0])
	}
	if got[2].Filter != "F1130W" || got[2].Wavelength != 11.3 {
		t.Fatalf("wrong last filter %+v", got[2])
	}
}
