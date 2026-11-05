package multifilter

import (
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
)

const fitsBlockSize = 2880

// readImageWCS retrieves the WCS of the first 2-D FITS image HDU. Reading
// header blocks directly keeps this validation independent from FITS pixel I/O.
func readImageWCS(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	for hdu := 0; hdu < 64; hdu++ {
		cards := map[string]string{}
		foundEnd := false
		for blocks := 0; blocks < 16384; blocks++ {
			block := make([]byte, fitsBlockSize)
			if _, err := io.ReadFull(f, block); err != nil {
				return nil, fmt.Errorf("read FITS header HDU %d: %w", hdu, err)
			}
			for start := 0; start < fitsBlockSize; start += 80 {
				card := string(block[start : start+80])
				key := strings.TrimSpace(card[:8])
				if key == "END" {
					foundEnd = true
					break
				}
				if card[8] == '=' {
					value := strings.TrimSpace(card[10:])
					if len(value) > 0 && value[0] == '\'' {
						if e := strings.Index(value[1:], "'"); e >= 0 {
							value = value[:e+2]
						}
					} else if i := strings.Index(value, "/"); i >= 0 {
						value = strings.TrimSpace(value[:i])
					}
					cards[key] = strings.TrimSpace(value)
				}
			}
			if foundEnd {
				break
			}
		}
		if !foundEnd {
			return nil, fmt.Errorf("FITS HDU %d missing END header card", hdu)
		}
		axisCount := headerInt(cards, "NAXIS", 0)
		if axisCount < 0 || axisCount > 99 {
			return nil, fmt.Errorf("invalid FITS NAXIS=%d", axisCount)
		}
		extension := strings.Trim(strings.TrimSpace(cards["XTENSION"]), "' ")
		if axisCount == 2 && (hdu == 0 || strings.EqualFold(extension, "IMAGE")) {
			return cards, nil
		}
		bitpix := headerInt(cards, "BITPIX", 0)
		if bitpix == 0 || bitpix%8 != 0 {
			return nil, fmt.Errorf("invalid FITS BITPIX=%d", bitpix)
		}
		elements := int64(0)
		if axisCount > 0 {
			elements = 1
			for i := 1; i <= axisCount; i++ {
				ax := int64(headerInt(cards, fmt.Sprintf("NAXIS%d", i), 0))
				if ax < 0 || (ax > 0 && elements > math.MaxInt64/ax) {
					return nil, fmt.Errorf("invalid FITS axis %d", i)
				}
				elements *= ax
			}
		}
		pcount := int64(headerInt(cards, "PCOUNT", 0))
		gcount := int64(headerInt(cards, "GCOUNT", 1))
		if pcount < 0 || gcount < 1 || (elements+pcount) > math.MaxInt64/gcount {
			return nil, fmt.Errorf("invalid FITS HDU size")
		}
		bytes := (elements + pcount) * gcount * int64(absInt(bitpix)/8)
		if bytes < 0 {
			return nil, fmt.Errorf("FITS HDU size overflow")
		}
		padded := (bytes + fitsBlockSize - 1) / fitsBlockSize * fitsBlockSize
		if _, err := f.Seek(padded, io.SeekCurrent); err != nil {
			return nil, fmt.Errorf("skip FITS payload: %w", err)
		}
	}
	return nil, fmt.Errorf("no 2D image HDU in %s", path)
}

func headerInt(cards map[string]string, key string, defaultVal int) int {
	raw, ok := cards[key]
	if !ok {
		return defaultVal
	}
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return defaultVal
	}
	return v
}
func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func wcsKey(key string) bool {
	switch key {
	case "CTYPE1", "CTYPE2", "CUNIT1", "CUNIT2", "CRPIX1", "CRPIX2", "CRVAL1", "CRVAL2",
		"CD1_1", "CD1_2", "CD2_1", "CD2_2", "PC1_1", "PC1_2", "PC2_1", "PC2_2",
		"CDELT1", "CDELT2", "CROTA1", "CROTA2", "LONPOLE", "LATPOLE", "RADESYS", "EQUINOX",
		"A_ORDER", "B_ORDER", "AP_ORDER", "BP_ORDER":
		return true
	}
	return strings.HasPrefix(key, "A_") || strings.HasPrefix(key, "B_") ||
		strings.HasPrefix(key, "AP_") || strings.HasPrefix(key, "BP_") ||
		strings.HasPrefix(key, "PV1_") || strings.HasPrefix(key, "PV2_")
}

func numericCard(s string) (float64, bool) {
	s = strings.Trim(strings.TrimSpace(s), "'")
	s = strings.ReplaceAll(strings.ReplaceAll(s, "D", "E"), "d", "E")
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil
}

// samePixelGrid is deliberately conservative: equal shapes alone cannot
// establish celestial alignment. All recorded TAN/SIP WCS keys must match.
func samePixelGrid(a, b map[string]string) (bool, string) {
	for _, key := range []string{"CTYPE1", "CTYPE2", "CRPIX1", "CRPIX2", "CRVAL1", "CRVAL2"} {
		if _, ok := a[key]; !ok {
			return false, "missing WCS " + key
		}
		if _, ok := b[key]; !ok {
			return false, "missing WCS " + key
		}
	}
	hasTransform := false
	for _, key := range []string{"CD1_1", "PC1_1", "CDELT1"} {
		if _, ok := a[key]; ok {
			hasTransform = true
			break
		}
	}
	if !hasTransform {
		return false, "missing pixel-scale WCS matrix"
	}
	keys := map[string]bool{}
	for key := range a {
		if wcsKey(key) {
			keys[key] = true
		}
	}
	for key := range b {
		if wcsKey(key) {
			keys[key] = true
		}
	}
	for key := range keys {
		va, oka := a[key]
		vb, okb := b[key]
		if !oka || !okb {
			return false, "WCS keyword mismatch: " + key
		}
		na, fa := numericCard(va)
		nb, fb := numericCard(vb)
		if fa && fb {
			tol := math.Max(1e-11, math.Max(math.Abs(na), math.Abs(nb))*1e-9)
			if math.Abs(na-nb) > tol {
				return false, "WCS coordinate mismatch: " + key
			}
		} else if strings.TrimSpace(va) != strings.TrimSpace(vb) {
			return false, "WCS text mismatch: " + key
		}
	}
	return true, ""
}
