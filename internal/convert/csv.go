package convert

import (
	"encoding/csv"
	"fmt"
	"io"
	"strings"
)

// Coordinate column pairs, first match wins.
var coordinatePairs = [][2]string{
	{"longitude", "latitude"},
	{"lon", "lat"},
	{"lng", "lat"},
	{"long", "lat"},
	{"x", "y"},
}

// CSVAxes finds an explicit longitude and latitude column in a CSV header.
func CSVAxes(r io.Reader) (x, y string, err error) {
	record, err := csv.NewReader(r).Read()
	if err != nil {
		return "", "", fmt.Errorf("csv header: %w", err)
	}
	columns := map[string]string{}
	for _, name := range record {
		name = strings.TrimPrefix(strings.TrimSpace(name), "\uFEFF")
		columns[strings.ToLower(name)] = name
	}
	for _, pair := range coordinatePairs {
		xName, xOK := columns[pair[0]]
		yName, yOK := columns[pair[1]]
		if xOK && yOK {
			return xName, yName, nil
		}
	}
	return "", "", fmt.Errorf("csv needs longitude and latitude columns")
}
