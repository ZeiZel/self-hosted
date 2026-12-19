package sources

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const maxArchiveBytes int64 = 100 << 20
const maxArchiveFiles = 10000

// ExtractArchive accepts regular files and directories only. Paths and file sizes
// are checked before any file is written; links and duplicate paths are rejected.
func ExtractArchive(archive, destination string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() || st.Size() > maxArchiveBytes {
		return fmt.Errorf("invalid or oversized chart archive")
	}
	gz, err := gzip.NewReader(io.LimitReader(f, maxArchiveBytes+1))
	if err != nil {
		return fmt.Errorf("invalid gzip archive")
	}
	defer gz.Close()
	reader := tar.NewReader(gz)
	seen := map[string]bool{}
	var total int64
	count := 0
	for {
		h, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("invalid chart archive")
		}
		count++
		if count > maxArchiveFiles {
			return fmt.Errorf("archive contains too many entries")
		}
		name := h.Name
		if name == "" || strings.ContainsAny(name, "\\:\x00") || strings.HasPrefix(name, "/") {
			return fmt.Errorf("invalid archive path")
		}
		clean := filepath.Clean(filepath.FromSlash(name))
		if clean == "." && h.Typeflag == tar.TypeDir {
			continue
		}
		if clean == "." || clean == ".." || filepath.IsAbs(clean) || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return fmt.Errorf("archive path escapes root")
		}
		key := strings.ToLower(clean)
		if seen[key] {
			return fmt.Errorf("duplicate archive path")
		}
		seen[key] = true
		path := filepath.Join(destination, clean)
		switch h.Typeflag {
		case tar.TypeDir:
			if err = os.MkdirAll(path, 0700); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if h.Size < 0 || h.Size > maxArchiveBytes-total {
				return fmt.Errorf("archive exceeds extraction limit")
			}
			total += h.Size
			if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				return err
			}
			out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return err
			}
			n, copyErr := io.CopyN(out, reader, h.Size)
			closeErr := out.Close()
			if copyErr != nil || n != h.Size {
				return fmt.Errorf("truncated chart archive")
			}
			if closeErr != nil {
				return closeErr
			}
		default:
			return fmt.Errorf("archive contains unsupported link or special file")
		}
	}
	return nil
}
