package convert

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const maxZipEntries = 32

// ExtractShapefile unpacks one shapefile and requires a non-empty .prj.
func ExtractShapefile(zipPath, dest string, maxBytes int64) (string, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", fmt.Errorf("zip: %w", err)
	}
	defer zr.Close()
	if len(zr.File) == 0 || len(zr.File) > maxZipEntries {
		return "", fmt.Errorf("zip must contain one shapefile")
	}
	if err := os.MkdirAll(dest, 0o700); err != nil {
		return "", err
	}

	var total int64
	var shp string
	for _, file := range zr.File {
		name, err := safeZipName(file.Name)
		if err != nil {
			return "", err
		}
		if name == "" || strings.HasSuffix(file.Name, "/") {
			continue
		}
		target := filepath.Join(dest, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return "", err
		}
		n, err := extractFile(file, target, maxBytes-total)
		if err != nil {
			return "", err
		}
		total += n
		if strings.EqualFold(filepath.Ext(name), ".shp") {
			if shp != "" {
				return "", fmt.Errorf("zip must contain one shapefile")
			}
			shp = target
		}
	}
	if shp == "" {
		return "", fmt.Errorf("zip must contain one shapefile")
	}
	prj, err := sibling(shp, ".prj")
	if err != nil {
		return "", fmt.Errorf("shapefile is missing a .prj")
	}
	info, err := os.Stat(prj)
	if err != nil || info.Size() == 0 {
		return "", fmt.Errorf("shapefile is missing a .prj")
	}
	return shp, nil
}

func safeZipName(name string) (string, error) {
	name = strings.ReplaceAll(name, `\`, "/")
	if strings.HasPrefix(name, "/") || strings.Contains(name, ":") {
		return "", fmt.Errorf("zip entry %q is not allowed", name)
	}
	clean := path.Clean(name)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("zip entry %q is not allowed", name)
	}
	return clean, nil
}

func extractFile(file *zip.File, dest string, budget int64) (int64, error) {
	if budget < 0 {
		return 0, fmt.Errorf("shapefile zip exceeds the size limit")
	}
	src, err := file.Open()
	if err != nil {
		return 0, err
	}
	defer src.Close()

	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		return 0, err
	}
	defer out.Close()

	n, err := io.Copy(out, io.LimitReader(src, budget+1))
	if err != nil {
		return n, err
	}
	if n > budget {
		return n, fmt.Errorf("shapefile zip exceeds the size limit")
	}
	return n, out.Close()
}

func sibling(shp, ext string) (string, error) {
	stem := strings.TrimSuffix(filepath.Base(shp), filepath.Ext(shp))
	entries, err := os.ReadDir(filepath.Dir(shp))
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		if strings.EqualFold(entry.Name(), stem+ext) {
			return filepath.Join(filepath.Dir(shp), entry.Name()), nil
		}
	}
	return "", fmt.Errorf("missing %s", ext)
}
