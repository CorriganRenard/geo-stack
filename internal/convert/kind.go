package convert

import (
	"path"
	"strings"
	"unicode"
)

// Kind is a supported upload format.
type Kind string

const (
	KindUnknown      Kind = ""
	KindGeoJSON      Kind = "geojson"
	KindShapefileZip Kind = "shapefile"
	KindGeoPackage   Kind = "gpkg"
	KindGPX          Kind = "gpx"
	KindKML          Kind = "kml"
	KindKMZ          Kind = "kmz"
	KindCSV          Kind = "csv"
	KindGeoTIFF      Kind = "geotiff"
)

// KindOf maps a filename suffix to a converter input.
func KindOf(filename string) Kind {
	switch strings.ToLower(path.Ext(filename)) {
	case ".geojson", ".json":
		return KindGeoJSON
	case ".zip":
		return KindShapefileZip
	case ".gpkg":
		return KindGeoPackage
	case ".gpx":
		return KindGPX
	case ".kml":
		return KindKML
	case ".kmz":
		return KindKMZ
	case ".csv":
		return KindCSV
	case ".tif", ".tiff", ".geotiff":
		return KindGeoTIFF
	default:
		return KindUnknown
	}
}

func implicitWGS84(kind Kind) bool {
	switch kind {
	case KindGeoJSON, KindKML, KindKMZ, KindGPX, KindCSV:
		return true
	default:
		return false
	}
}

// DisplayName is the filename without its suffix.
func DisplayName(filename string) string {
	base := path.Base(filename)
	stem := strings.TrimSuffix(base, path.Ext(base))
	if stem == "" || stem == "." {
		return base
	}
	return stem
}

// TileLayerName is a Tippecanoe layer name derived from the filename.
func TileLayerName(filename string) string {
	var b strings.Builder
	for _, r := range DisplayName(filename) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else if b.Len() > 0 {
			b.WriteByte('_')
		}
	}
	name := strings.Trim(b.String(), "_")
	if name == "" {
		return "layer"
	}
	if len(name) > 32 {
		return name[:32]
	}
	return name
}
