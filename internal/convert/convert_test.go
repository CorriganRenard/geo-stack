package convert

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKindAndNames(t *testing.T) {
	cases := map[string]Kind{
		"roads.geojson": KindGeoJSON,
		"roads.json":    KindGeoJSON,
		"roads.zip":     KindShapefileZip,
		"roads.gpkg":    KindGeoPackage,
		"track.gpx":     KindGPX,
		"place.kml":     KindKML,
		"place.kmz":     KindKMZ,
		"sites.csv":     KindCSV,
		"photo.tif":     KindGeoTIFF,
		"photo.tiff":    KindGeoTIFF,
		"notes.txt":     KindUnknown,
	}
	for name, kind := range cases {
		if got := KindOf(name); got != kind {
			t.Fatalf("%s: got %s", name, got)
		}
	}
	if DisplayName("roads.geojson") != "roads" || TileLayerName("North roads.geojson") != "North_roads" {
		t.Fatalf("names %s %s", DisplayName("roads.geojson"), TileLayerName("North roads.geojson"))
	}
	if TileLayerName("---.geojson") != "layer" {
		t.Fatal(TileLayerName("---.geojson"))
	}
}

func TestCSVAxes(t *testing.T) {
	x, y, err := CSVAxes(strings.NewReader("name,Lon,Lat\n"))
	if err != nil || x != "Lon" || y != "Lat" {
		t.Fatalf("%s %s %v", x, y, err)
	}
	if _, _, err := CSVAxes(strings.NewReader("name,value\n")); err == nil {
		t.Fatal("expected missing coordinates")
	}
}

func TestShapefileZipRequiresPrj(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "roads.zip")
	writeZip(t, zipPath, map[string]string{
		"roads.shp": "shp",
		"../evil":   "nope",
	})
	if _, err := ExtractShapefile(zipPath, filepath.Join(dir, "out"), 1<<20); err == nil {
		t.Fatal("expected zip entry to be rejected")
	}

	writeZip(t, zipPath, map[string]string{"roads.shp": "shp", "roads.shx": "shx"})
	if _, err := ExtractShapefile(zipPath, filepath.Join(dir, "noprj"), 1<<20); err == nil || !strings.Contains(err.Error(), ".prj") {
		t.Fatalf("expected missing prj, got %v", err)
	}

	writeZip(t, zipPath, map[string]string{"roads.shp": "shp", "roads.prj": "PROJ"})
	shp, err := ExtractShapefile(zipPath, filepath.Join(dir, "ok"), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(shp) != "roads.shp" {
		t.Fatal(shp)
	}
}

func TestReadHeader(t *testing.T) {
	var buf [127]byte
	copy(buf[:], "PMTiles")
	buf[7] = 3
	buf[100] = 0
	buf[101] = 14
	putE7(buf[102:106], -112.1)
	putE7(buf[106:110], 33.4)
	putE7(buf[110:114], -111.5)
	putE7(buf[114:118], 33.9)

	header, err := ReadHeader(bytes.NewReader(buf[:]))
	if err != nil {
		t.Fatal(err)
	}
	if header.MinZoom != 0 || header.MaxZoom != 14 || header.MinLon != -112.1 || header.MaxLat != 33.9 {
		t.Fatalf("%+v", header)
	}
}

func TestConvertGeoJSON(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "roads.geojson")
	if err := os.WriteFile(src, []byte(`{"type":"FeatureCollection","features":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	script := &fakeRunner{info: `{
		"layers":[{"name":"roads","featureCount":1,"geometryFields":[
			{"type":"Polygon","coordinateSystem":{"wkt":"GEOGCS[\"WGS 84\"]"}}
		]}]
	}`}
	result, err := Run(context.Background(), script, Input{
		Dir: dir, Path: src, Filename: "roads.geojson", MaxZoom: 14,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Format != "pmtiles" || result.SidecarPath == "" || !result.Bounds || *result.MaxZoom != 14 {
		t.Fatalf("%+v", result)
	}
	joined := strings.Join(script.lines, "\n")
	for _, want := range []string{"EPSG:4326", "EPSG:3857", "Parquet", "tippecanoe", "-z 14"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %s in %s", want, joined)
		}
	}
}

func TestConvertRejectsRasterWithoutCRS(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "scan.tif")
	if err := os.WriteFile(src, []byte("tif"), 0o600); err != nil {
		t.Fatal(err)
	}
	script := &fakeRunner{raster: `{"coordinateSystem":{"wkt":""}}`}
	_, err := Run(context.Background(), script, Input{Dir: dir, Path: src, Filename: "scan.tif", MaxZoom: 14})
	if err == nil || !strings.Contains(err.Error(), "no CRS") {
		t.Fatal(err)
	}
	if len(script.lines) != 1 {
		t.Fatalf("warp should not run: %v", script.lines)
	}
}

func TestParseRasterExtent(t *testing.T) {
	info, err := ParseRaster(`{"coordinateSystem":{"wkt":"PROJCS[]"},"wgs84Extent":{"coordinates":[[[ -112.2, 33.3 ],[ -111.4, 33.8 ]]]}}`)
	if err != nil {
		t.Fatal(err)
	}
	if !info.HasCRS || !info.HasBounds || info.MinLon != -112.2 || info.MaxLat != 33.8 {
		t.Fatalf("%+v", info)
	}
}

type fakeRunner struct {
	info   string
	raster string
	lines  []string
}

func (f *fakeRunner) Run(_ context.Context, _ string, name string, args ...string) (string, error) {
	f.lines = append(f.lines, name+" "+strings.Join(args, " "))
	switch name {
	case "ogrinfo":
		return f.info, nil
	case "gdalinfo":
		return f.raster, nil
	case "ogr2ogr":
		for _, arg := range args {
			if strings.HasSuffix(arg, ".geojsonl") || strings.HasSuffix(arg, ".parquet") {
				if err := os.WriteFile(arg, []byte("{\"type\":\"Feature\"}\n"), 0o600); err != nil {
					return "", err
				}
			}
		}
		return "", nil
	case "tippecanoe":
		out := flagValue(args, "-o")
		return "", writeTestArchive(out)
	default:
		return "", nil
	}
}

func flagValue(args []string, name string) string {
	for i, arg := range args {
		if arg == name && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func writeTestArchive(path string) error {
	var buf [127]byte
	copy(buf[:], "PMTiles")
	buf[7] = 3
	buf[101] = 14
	putE7(buf[102:106], -112)
	putE7(buf[106:110], 33)
	putE7(buf[110:114], -111)
	putE7(buf[114:118], 34)
	return os.WriteFile(path, buf[:], 0o600)
}

func putE7(dst []byte, deg float64) {
	binary.LittleEndian.PutUint32(dst, uint32(int32(deg*1e7)))
}

func writeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
}
