package sources

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// snapshot copies a bounded source to private staging, rejecting all links.
func snapshot(source, cache string) (string, error) {
	rel, err := filepath.Rel(source, cache)
	if err != nil {
		return "", err
	}
	if rel == "." || rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("source contains its cache directory")
	}
	if err = os.MkdirAll(cache, 0700); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(cache, ".staging-")
	if err != nil {
		return "", err
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(stage)
		}
	}()
	count := 0
	var total int64
	err = filepath.WalkDir(source, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		target := filepath.Join(stage, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0700)
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("links are not allowed in source trees")
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("non-regular source file")
		}
		count++
		total += info.Size()
		if count > maxArchiveFiles || info.Size() < 0 || total > maxArchiveBytes {
			return fmt.Errorf("source exceeds cache limits")
		}
		input, err := os.Open(path)
		if err != nil {
			return err
		}
		defer input.Close()
		output, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		n, copyErr := io.Copy(output, io.LimitReader(input, info.Size()+1))
		closeErr := output.Close()
		if copyErr != nil {
			return copyErr
		}
		if n != info.Size() {
			return fmt.Errorf("source changed while caching")
		}
		return closeErr
	})
	if err != nil {
		return "", err
	}
	ok = true
	return stage, nil
}

// DigestTree verifies the exact bytes and names of an immutable cache object.
func DigestTree(base string) (string, error) {
	h := sha256.New()
	count := 0
	var total int64
	err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("cache contains link")
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("cache contains special file")
		}
		count++
		total += info.Size()
		if count > maxArchiveFiles || info.Size() < 0 || total > maxArchiveBytes {
			return fmt.Errorf("cache exceeds limits")
		}
		rel, err := filepath.Rel(base, path)
		if err != nil {
			return err
		}
		io.WriteString(h, filepath.ToSlash(rel))
		h.Write([]byte{0})
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		fileHash := sha256.New()
		n, copyErr := io.Copy(fileHash, io.LimitReader(f, info.Size()+1))
		closeErr := f.Close()
		if copyErr != nil {
			return copyErr
		}
		if n != info.Size() {
			return fmt.Errorf("cache changed during verification")
		}
		if closeErr != nil {
			return closeErr
		}
		h.Write(fileHash.Sum(nil))
		return nil
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
