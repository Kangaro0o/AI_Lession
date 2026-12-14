// Package media decodes the data URLs produced by the courseware and writes
// them as image files.
package media

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const MaxImageBytes = 8 << 20

var ErrNotImage = errors.New("not an image data URL")
var ErrTooLarge = errors.New("image too large")

// DecodeDataURL accepts only image/jpeg, image/png and image/webp data URLs.
func DecodeDataURL(data string) ([]byte, string, error) {
	data = strings.TrimSpace(data)
	if !strings.HasPrefix(data, "data:image/") {
		return nil, "", ErrNotImage
	}
	comma := strings.IndexByte(data, ',')
	if comma < 0 {
		return nil, "", ErrNotImage
	}
	head := data[:comma]
	body := data[comma+1:]
	var ext string
	switch {
	case strings.Contains(head, "image/jpeg"), strings.Contains(head, "image/jpg"):
		ext = ".jpg"
	case strings.Contains(head, "image/png"):
		ext = ".png"
	case strings.Contains(head, "image/webp"):
		ext = ".webp"
	default:
		return nil, "", ErrNotImage
	}
	if !strings.Contains(head, ";base64") {
		return nil, "", ErrNotImage
	}
	raw, err := base64.StdEncoding.DecodeString(body)
	if err != nil {
		return nil, "", fmt.Errorf("bad base64: %w", err)
	}
	if len(raw) > MaxImageBytes {
		return nil, "", ErrTooLarge
	}
	if len(raw) < 16 {
		return nil, "", ErrNotImage
	}
	return raw, ext, nil
}

// SaveDataURLNamed writes the decoded image to a deterministic base name
// (replacing any previous file with the same base and a different image
// extension).  It is used for /api/submit so a re-submit of the same
// (round, task, group) replaces the stored screenshot, matching the
// overwrite semantics of the original server.
func SaveDataURLNamed(dir, baseDir, base, data string) (relPath, absPath string, err error) {
	raw, ext, err := DecodeDataURL(data)
	if err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", "", err
	}
	base = sanitize(base)
	absPath = filepath.Join(dir, base+ext)
	// Write to a temporary file in the same directory and rename it into
	// place.  A failed write therefore never deletes the previous screenshot;
	// only a successful replacement removes the old other-extension file.
	tmp, err := os.CreateTemp(dir, ".upload-*"+ext)
	if err != nil {
		return "", "", err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		cleanup()
		return "", "", err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		cleanup()
		return "", "", err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return "", "", err
	}
	if err := os.Rename(tmpName, absPath); err != nil {
		cleanup()
		return "", "", err
	}
	matches, _ := filepath.Glob(filepath.Join(dir, base+".*"))
	for _, old := range matches {
		if old != absPath {
			_ = os.Remove(old)
		}
	}
	if baseDir != "" {
		if rel, e := filepath.Rel(baseDir, absPath); e == nil {
			relPath = filepath.ToSlash(rel)
		}
	}
	if relPath == "" {
		relPath = absPath
	}
	return relPath, absPath, nil
}

// SaveDataURL writes the decoded image into dir.  hint must already be a
// short, filesystem-safe ASCII label.  It returns a path relative to baseDir
// when baseDir is supplied, otherwise the absolute path.
func SaveDataURL(dir, baseDir, hint, data string) (relPath, absPath string, err error) {
	raw, ext, err := DecodeDataURL(data)
	if err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", "", err
	}
	name := fmt.Sprintf("%s-%d%s", sanitize(hint), time.Now().UnixNano(), ext)
	absPath = filepath.Join(dir, name)
	if err := os.WriteFile(absPath, raw, 0o644); err != nil {
		_ = os.Remove(absPath)
		return "", "", err
	}
	if baseDir != "" {
		if rel, e := filepath.Rel(baseDir, absPath); e == nil {
			relPath = filepath.ToSlash(rel)
		}
	}
	if relPath == "" {
		relPath = absPath
	}
	return relPath, absPath, nil
}

func sanitize(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		out = "shot"
	}
	if len(out) > 80 {
		out = out[:80]
	}
	return out
}
