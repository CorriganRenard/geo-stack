package api

import (
	"errors"
	"path"
	"strings"
)

var errBadName = errors.New("filename is required")

// SafeName keeps the base name of an upload and rejects empty or control-character names.
func SafeName(name string) (string, error) {
	name = strings.TrimSpace(name)
	name = path.Base(strings.ReplaceAll(name, `\`, `/`))
	if name == "" || name == "." || name == ".." || len(name) > 200 {
		return "", errBadName
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return "", errBadName
		}
	}
	return name, nil
}
