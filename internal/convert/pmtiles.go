package convert

import (
	"encoding/binary"
	"fmt"
	"io"
)

// Header is the geographic range stored in a PMTiles v3 archive.
type Header struct {
	MinZoom int
	MaxZoom int
	MinLon  float64
	MinLat  float64
	MaxLon  float64
	MaxLat  float64
}

// ReadHeader reads the fixed PMTiles v3 header.
func ReadHeader(r io.Reader) (Header, error) {
	var buf [127]byte
	if _, err := io.ReadFull(r, buf[:]); err != nil {
		return Header{}, fmt.Errorf("pmtiles header: %w", err)
	}
	if string(buf[:7]) != "PMTiles" || buf[7] != 3 {
		return Header{}, fmt.Errorf("not a PMTiles v3 archive")
	}
	return Header{
		MinZoom: int(buf[100]),
		MaxZoom: int(buf[101]),
		MinLon:  float64(int32(binary.LittleEndian.Uint32(buf[102:106]))) / 1e7,
		MinLat:  float64(int32(binary.LittleEndian.Uint32(buf[106:110]))) / 1e7,
		MaxLon:  float64(int32(binary.LittleEndian.Uint32(buf[110:114]))) / 1e7,
		MaxLat:  float64(int32(binary.LittleEndian.Uint32(buf[114:118]))) / 1e7,
	}, nil
}
