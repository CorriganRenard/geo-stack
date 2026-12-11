package api

import "testing"

func TestSafeName(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{in: "counties.geojson", want: "counties.geojson"},
		{in: `C:\data\parcels.shp`, want: "parcels.shp"},
		{in: "a/b/layer.tif", want: "layer.tif"},
		{in: "  roads.pmtiles  ", want: "roads.pmtiles"},
		{in: "", wantErr: true},
		{in: ".", wantErr: true},
		{in: "..", wantErr: true},
		{in: "bad\nname.tif", wantErr: true},
	}
	for _, tt := range tests {
		got, err := SafeName(tt.in)
		if tt.wantErr {
			if err == nil {
				t.Fatalf("SafeName(%q) succeeded", tt.in)
			}
			continue
		}
		if err != nil {
			t.Fatalf("SafeName(%q): %v", tt.in, err)
		}
		if got != tt.want {
			t.Fatalf("SafeName(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
