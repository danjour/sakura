package imageinput

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"sakura/internal/sakuraruntime"
)

const MaxImageBytes = 10 << 20

func LoadFile(path string, workspaceRoot string) (sakuraruntime.ImageBlock, error) {
	resolved := path
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(workspaceRoot, resolved)
	}

	info, err := os.Stat(resolved)
	if err != nil {
		return sakuraruntime.ImageBlock{}, fmt.Errorf("image file not found: %s", path)
	}
	if !info.Mode().IsRegular() {
		return sakuraruntime.ImageBlock{}, fmt.Errorf("image file must be a regular file: %s", path)
	}
	if info.Size() > MaxImageBytes {
		return sakuraruntime.ImageBlock{}, fmt.Errorf("image %s is larger than the 10 MiB limit", path)
	}

	file, err := os.Open(resolved)
	if err != nil {
		return sakuraruntime.ImageBlock{}, fmt.Errorf("cannot open image %s: %w", path, err)
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, MaxImageBytes+1))
	if err != nil {
		return sakuraruntime.ImageBlock{}, fmt.Errorf("cannot read image %s: %w", path, err)
	}

	if len(data) > MaxImageBytes {
		return sakuraruntime.ImageBlock{}, fmt.Errorf("image %s is larger than the 10 MiB limit", path)
	}

	sniffLen := len(data)
	if sniffLen > 512 {
		sniffLen = 512
	}
	mediaType := sakuraruntime.NormalizeImageMediaType(http.DetectContentType(data[:sniffLen]))
	if mediaType == "" {
		return sakuraruntime.ImageBlock{}, fmt.Errorf("unsupported image type for %s (allowed: png, jpeg, gif, webp)", path)
	}

	return sakuraruntime.ImageBlock{MediaType: mediaType, Data: data}, nil
}
