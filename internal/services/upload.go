package services

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var (
	ErrUploadTooLarge = errors.New("ukuran file melebihi batas")
	ErrUploadType     = errors.New("tipe file tidak diizinkan")
)

// Allowed image magic / content types for payment proofs and gallery.
var allowedImages = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
}

func DetectImageType(header []byte) (string, string, bool) {
	ct := http.DetectContentType(header)
	ext, ok := allowedImages[ct]
	return ct, ext, ok
}

// SaveUpload validates and stores an uploaded image under baseDir/subdir.
// Returns relative path for DB storage (e.g. payments/20261128-ab12.jpg).
func SaveUpload(file multipart.File, hdr *multipart.FileHeader, baseDir, subdir string, maxBytes int64) (string, error) {
	if hdr.Size > maxBytes && hdr.Size > 0 {
		return "", ErrUploadTooLarge
	}
	limited := io.LimitReader(file, maxBytes+1)
	buf := make([]byte, 512)
	n, err := limited.Read(buf)
	if err != nil && err != io.EOF {
		return "", err
	}
	ct, ext, ok := DetectImageType(buf[:n])
	_ = ct
	if !ok {
		return "", ErrUploadType
	}

	randBytes := make([]byte, 6)
	if _, err := rand.Read(randBytes); err != nil {
		return "", err
	}
	name := fmt.Sprintf("%s-%s%s", time.Now().Format("20060102-150405"), hex.EncodeToString(randBytes), ext)
	rel := filepath.ToSlash(filepath.Join(subdir, name))
	absDir := filepath.Join(baseDir, subdir)
	if err := os.MkdirAll(absDir, 0o750); err != nil {
		return "", err
	}
	absPath := filepath.Join(baseDir, rel)

	out, err := os.OpenFile(absPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o640)
	if err != nil {
		return "", err
	}
	defer out.Close()

	if _, err := out.Write(buf[:n]); err != nil {
		os.Remove(absPath)
		return "", err
	}
	written, err := io.Copy(out, limited)
	if err != nil {
		os.Remove(absPath)
		return "", err
	}
	if int64(n)+written > maxBytes {
		os.Remove(absPath)
		return "", ErrUploadTooLarge
	}
	return rel, nil
}

func SanitizeFilename(name string) string {
	name = filepath.Base(name)
	name = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			return r
		}
		return '_'
	}, name)
	return name
}
