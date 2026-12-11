package convert

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

// LayerInfo is one vector layer reported by ogrinfo.
type LayerInfo struct {
	Name        string
	Count       *int
	HasGeometry bool
	HasCRS      bool
}

// ParseLayers reads `ogrinfo -json -so` output.
func ParseLayers(raw string) ([]LayerInfo, error) {
	var doc struct {
		Layers []struct {
			Name         string `json:"name"`
			FeatureCount *int   `json:"featureCount"`
			Geometry     []struct {
				Type             string `json:"type"`
				CoordinateSystem crs    `json:"coordinateSystem"`
			} `json:"geometryFields"`
		} `json:"layers"`
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return nil, fmt.Errorf("ogrinfo: %w", err)
	}
	layers := make([]LayerInfo, 0, len(doc.Layers))
	for _, layer := range doc.Layers {
		info := LayerInfo{Name: layer.Name, Count: layer.FeatureCount}
		for _, geom := range layer.Geometry {
			if geom.Type == "" || strings.EqualFold(geom.Type, "None") {
				continue
			}
			info.HasGeometry = true
			if strings.TrimSpace(geom.CoordinateSystem.WKT) != "" {
				info.HasCRS = true
			}
			break
		}
		layers = append(layers, info)
	}
	return layers, nil
}

// RasterInfo is the CRS and WGS84 extent reported by gdalinfo.
type RasterInfo struct {
	HasCRS    bool
	HasBounds bool
	MinLon    float64
	MinLat    float64
	MaxLon    float64
	MaxLat    float64
}

// ParseRaster reads `gdalinfo -json` output.
func ParseRaster(raw string) (RasterInfo, error) {
	var doc struct {
		CoordinateSystem crs `json:"coordinateSystem"`
		WGS84Extent      struct {
			Coordinates [][][2]float64 `json:"coordinates"`
		} `json:"wgs84Extent"`
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return RasterInfo{}, fmt.Errorf("gdalinfo: %w", err)
	}
	info := RasterInfo{HasCRS: strings.TrimSpace(doc.CoordinateSystem.WKT) != ""}
	minLon, minLat := math.Inf(1), math.Inf(1)
	maxLon, maxLat := math.Inf(-1), math.Inf(-1)
	points := 0
	for _, ring := range doc.WGS84Extent.Coordinates {
		for _, point := range ring {
			if math.IsNaN(point[0]) || math.IsNaN(point[1]) {
				continue
			}
			points++
			minLon = math.Min(minLon, point[0])
			minLat = math.Min(minLat, point[1])
			maxLon = math.Max(maxLon, point[0])
			maxLat = math.Max(maxLat, point[1])
		}
	}
	if points > 0 {
		info.HasBounds = true
		info.MinLon, info.MinLat, info.MaxLon, info.MaxLat = minLon, minLat, maxLon, maxLat
	}
	return info, nil
}

type crs struct {
	WKT string `json:"wkt"`
}
