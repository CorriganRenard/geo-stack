package convert

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

const maxUncompressed = 1 << 30

// Input is one downloaded upload.
type Input struct {
	Dir      string
	Path     string
	Filename string
	MaxZoom  int
}

// Result is the draw artifact and, for vectors, the GeoParquet sidecar.
type Result struct {
	DrawPath    string
	SidecarPath string
	Format      string
	MinZoom     *int
	MaxZoom     *int
	MinLon      float64
	MinLat      float64
	MaxLon      float64
	MaxLat      float64
	Bounds      bool
}

// Run converts one upload into published artifacts in Dir.
func Run(ctx context.Context, runner Runner, in Input) (Result, error) {
	kind := KindOf(in.Filename)
	switch kind {
	case KindUnknown:
		return Result{}, fmt.Errorf("unsupported file %s", in.Filename)
	case KindGeoTIFF:
		return runRaster(ctx, runner, in)
	default:
		return runVector(ctx, runner, in, kind)
	}
}

func runVector(ctx context.Context, runner Runner, in Input, kind Kind) (Result, error) {
	src := in.Path
	var openOpts []string
	if kind == KindShapefileZip {
		shp, err := ExtractShapefile(in.Path, filepath.Join(in.Dir, "shp"), maxUncompressed)
		if err != nil {
			return Result{}, err
		}
		src = shp
	}
	if kind == KindCSV {
		f, err := os.Open(in.Path)
		if err != nil {
			return Result{}, err
		}
		x, y, err := CSVAxes(f)
		f.Close()
		if err != nil {
			return Result{}, err
		}
		openOpts = []string{"-oo", "X_POSSIBLE_NAMES=" + x, "-oo", "Y_POSSIBLE_NAMES=" + y}
	}

	infoArgs := append([]string{"-json", "-so"}, openOpts...)
	infoArgs = append(infoArgs, src)
	raw, err := runner.Run(ctx, in.Dir, "ogrinfo", infoArgs...)
	if err != nil {
		return Result{}, err
	}
	layers, err := ParseLayers(raw)
	if err != nil {
		return Result{}, err
	}
	if err := usableLayers(kind, layers); err != nil {
		return Result{}, err
	}

	geojsonl := filepath.Join(in.Dir, "layer.geojsonl")
	wrote := false
	for _, layer := range layers {
		if !layer.HasGeometry || (layer.Count != nil && *layer.Count == 0) {
			continue
		}
		args := append([]string{}, openOpts...)
		args = append(args,
			"-f", "GeoJSONSeq",
			"-lco", "RS=NO",
			"-nlt", "PROMOTE_TO_MULTI",
			"-mapFieldType", "Date=String,DateTime=String,Time=String",
		)
		// GDAL 3.11 rejects -a_srs together with -t_srs. CSV coordinates have
		// no source CRS, so assign WGS84. Everything else is reprojected to it.
		if kind == KindCSV {
			args = append(args, "-a_srs", "EPSG:4326")
		} else {
			args = append(args, "-t_srs", "EPSG:4326")
		}
		if wrote {
			args = append(args, "-append")
		}
		args = append(args, geojsonl, src)
		if layer.Name != "" {
			args = append(args, layer.Name)
		}
		if _, err := runner.Run(ctx, in.Dir, "ogr2ogr", args...); err != nil {
			return Result{}, err
		}
		wrote = true
	}
	if !wrote {
		return Result{}, fmt.Errorf("no features")
	}
	stat, err := os.Stat(geojsonl)
	if err != nil {
		return Result{}, fmt.Errorf("no features")
	}
	if stat.Size() == 0 {
		return Result{}, fmt.Errorf("no features")
	}

	parquet := filepath.Join(in.Dir, "layer.parquet")
	if _, err := runner.Run(ctx, in.Dir, "ogr2ogr",
		"-f", "Parquet",
		"-t_srs", "EPSG:3857",
		"-nlt", "PROMOTE_TO_MULTI",
		"-lco", "COMPRESSION=ZSTD",
		parquet, geojsonl,
	); err != nil {
		return Result{}, err
	}

	pmtiles := filepath.Join(in.Dir, "layer.pmtiles")
	zoom := strconv.Itoa(in.MaxZoom)
	if _, err := runner.Run(ctx, in.Dir, "tippecanoe",
		"-o", pmtiles,
		"-l", TileLayerName(in.Filename),
		"-Z0",
		"-z", zoom,
		"--drop-densest-as-needed",
		"--extend-zooms-if-still-dropping",
		"--force",
		"--read-parallel",
		geojsonl,
	); err != nil {
		return Result{}, err
	}

	archive, err := os.Open(pmtiles)
	if err != nil {
		return Result{}, err
	}
	defer archive.Close()
	header, err := ReadHeader(archive)
	if err != nil {
		return Result{}, err
	}
	minZoom, maxZoom := header.MinZoom, header.MaxZoom
	return Result{
		DrawPath:    pmtiles,
		SidecarPath: parquet,
		Format:      "pmtiles",
		MinZoom:     &minZoom,
		MaxZoom:     &maxZoom,
		MinLon:      header.MinLon,
		MinLat:      header.MinLat,
		MaxLon:      header.MaxLon,
		MaxLat:      header.MaxLat,
		Bounds:      true,
	}, nil
}

func usableLayers(kind Kind, layers []LayerInfo) error {
	usable := 0
	for _, layer := range layers {
		if !layer.HasGeometry || (layer.Count != nil && *layer.Count == 0) {
			continue
		}
		usable++
		if !implicitWGS84(kind) && !layer.HasCRS {
			name := layer.Name
			if name == "" {
				name = string(kind)
			}
			return fmt.Errorf("%s has no CRS", name)
		}
	}
	if usable == 0 {
		return fmt.Errorf("no features")
	}
	return nil
}

func runRaster(ctx context.Context, runner Runner, in Input) (Result, error) {
	raw, err := runner.Run(ctx, in.Dir, "gdalinfo", "-json", in.Path)
	if err != nil {
		return Result{}, err
	}
	info, err := ParseRaster(raw)
	if err != nil {
		return Result{}, err
	}
	if !info.HasCRS {
		return Result{}, fmt.Errorf("GeoTIFF has no CRS")
	}

	warped := filepath.Join(in.Dir, "warped.tif")
	if _, err := runner.Run(ctx, in.Dir, "gdalwarp",
		"-t_srs", "EPSG:3857",
		"-r", "bilinear",
		"-of", "GTiff",
		"-co", "TILED=YES",
		"-co", "COMPRESS=DEFLATE",
		in.Path, warped,
	); err != nil {
		return Result{}, err
	}
	cog := filepath.Join(in.Dir, "layer.tif")
	if _, err := runner.Run(ctx, in.Dir, "gdal_translate",
		"-of", "COG",
		"-co", "COMPRESS=DEFLATE",
		"-co", "BLOCKSIZE=512",
		warped, cog,
	); err != nil {
		return Result{}, err
	}

	raw, err = runner.Run(ctx, in.Dir, "gdalinfo", "-json", cog)
	if err != nil {
		return Result{}, err
	}
	info, err = ParseRaster(raw)
	if err != nil {
		return Result{}, err
	}
	result := Result{DrawPath: cog, Format: "cog", Bounds: info.HasBounds}
	if info.HasBounds {
		result.MinLon, result.MinLat = info.MinLon, info.MinLat
		result.MaxLon, result.MaxLat = info.MaxLon, info.MaxLat
	}
	return result, nil
}
