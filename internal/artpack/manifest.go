package artpack

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pridkett/therealms/world"
)

const maxManifestBytes = 128 << 10

type fileManifest struct {
	Format    string `json:"format"`
	Namespace string `json:"namespace"`
	Version   string `json:"version"`
	Assets    []struct {
		ID           string   `json:"id"`
		File         string   `json:"file"`
		Origin       string   `json:"origin"`
		PermittedUse string   `json:"permitted_use"`
		DyeColors    []string `json:"dye_colors,omitempty"`
	} `json:"assets"`
}

// ReadManifest loads only regular PNG files within the manifest directory.
func ReadManifest(path string) (world.ArtSkin, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return world.ArtSkin{}, err
	}
	defer root.Close()
	files := root.FS()
	data, err := readSmallFile(files, filepath.Base(path), maxManifestBytes)
	if err != nil {
		return world.ArtSkin{}, err
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	var manifest fileManifest
	if err := d.Decode(&manifest); err != nil {
		return world.ArtSkin{}, fmt.Errorf("decode art manifest: %w", err)
	}
	var extra any
	if err := d.Decode(&extra); !errors.Is(err, io.EOF) {
		return world.ArtSkin{}, fmt.Errorf("%w: manifest has trailing data", ErrInvalid)
	}
	skin := world.ArtSkin{Format: manifest.Format, Namespace: manifest.Namespace, Version: manifest.Version}
	var total int
	for _, entry := range manifest.Assets {
		if !fs.ValidPath(entry.File) || !strings.HasSuffix(entry.File, ".png") {
			return world.ArtSkin{}, fmt.Errorf("%w: %s needs a relative .png file within the pack", ErrInvalid, entry.ID)
		}
		image, err := readSmallFile(files, entry.File, MaxAssetBytes)
		if err != nil {
			return world.ArtSkin{}, fmt.Errorf("read %s: %w", entry.ID, err)
		}
		total += len(image)
		if total > MaxPackBytes {
			return world.ArtSkin{}, fmt.Errorf("%w: total image payload exceeds %d bytes", ErrInvalid, MaxPackBytes)
		}
		skin.Assets = append(skin.Assets, world.ArtAsset{
			ID: entry.ID, Origin: entry.Origin, PermittedUse: entry.PermittedUse,
			DyeColors: entry.DyeColors, PNG: image,
		})
	}
	skin, _, err = Validate(skin)
	return skin, err
}

func readSmallFile(files fs.FS, name string, limit int64) ([]byte, error) {
	info, err := fs.Stat(files, name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("%w: %s must be a regular file of at most %d bytes", ErrInvalid, name, limit)
	}
	file, err := files.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	contents, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err == nil && int64(len(contents)) > limit {
		err = fmt.Errorf("%w: %s exceeds %d bytes", ErrInvalid, name, limit)
	}
	return contents, err
}
