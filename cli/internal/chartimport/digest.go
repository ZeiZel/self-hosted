package chartimport

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// SourceDigest binds review to exact chart file names and contents, excluding
// only the descriptor and review record created by registration.
func SourceDigest(root string) (string, error) {
	h := sha256.New()
	count := 0
	var total int64
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "selfhost.yaml" || rel == ".selfhost-review.json" {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("chart contains a link")
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("chart contains a special file")
		}
		count++
		total += info.Size()
		if count > 10000 || info.Size() < 0 || total > 100<<20 {
			return fmt.Errorf("chart exceeds size limits")
		}
		io.WriteString(h, rel)
		h.Write([]byte{0})
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		fh := sha256.New()
		n, e := io.Copy(fh, io.LimitReader(f, info.Size()+1))
		closeErr := f.Close()
		if e != nil {
			return e
		}
		if n != info.Size() {
			return fmt.Errorf("chart changed while hashing")
		}
		if closeErr != nil {
			return closeErr
		}
		h.Write(fh.Sum(nil))
		return nil
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func VerifyReview(dir string) error {
	b, e := os.ReadFile(filepath.Join(dir, ".selfhost-review.json"))
	if e != nil {
		return fmt.Errorf("chart review is missing")
	}
	if len(b) > 1<<20 {
		return fmt.Errorf("chart review is too large")
	}
	var r Report
	if json.Unmarshal(b, &r) != nil || !r.Rendered || !r.Approved || len(r.Blockers) > 0 {
		return fmt.Errorf("chart review is incomplete")
	}
	digest, e := SourceDigest(dir)
	if e != nil {
		return e
	}
	if !strings.EqualFold(digest, r.Digest) {
		return fmt.Errorf("chart content changed after review")
	}
	return nil
}
