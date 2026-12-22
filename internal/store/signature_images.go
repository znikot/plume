package store

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	// SignatureImagesDirName 是设置目录下保存签名图片的子目录。
	SignatureImagesDirName = "signature-images"
	// SignatureImageMaxBytes 是单张签名图片的大小上限。
	SignatureImageMaxBytes = 5 << 20
	// SignatureImagesTotalMaxBytes 是单个签名中全部图片的大小上限。
	SignatureImagesTotalMaxBytes = 10 << 20
)

var (
	ErrSignatureImageTooLarge = errors.New("签名图片超过大小限制")
	ErrSignatureImageInvalid  = errors.New("签名图片格式不受支持")
	signatureImageHashRe      = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// SignatureImagesDir 返回设置目录下的签名图片目录。
func (s *Store) SignatureImagesDir() string {
	if s == nil {
		return ""
	}
	return filepath.Join(s.rootDir, SignatureImagesDirName)
}

// ValidSignatureImageHash 判断字符串是否为合法的 SHA-256 十六进制哈希。
func ValidSignatureImageHash(hash string) bool {
	return signatureImageHashRe.MatchString(strings.ToLower(strings.TrimSpace(hash)))
}

func signatureImageTypeAllowed(contentType string) bool {
	switch strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0])) {
	case "image/png", "image/jpeg", "image/jpg", "image/gif", "image/webp", "image/bmp":
		return true
	}
	return false
}

// SaveSignatureImage 将签名图片按内容哈希写入设置目录，返回哈希。
func (s *Store) SaveSignatureImage(data []byte) (string, error) {
	if s == nil {
		return "", errors.New("存储不可用")
	}
	if len(data) == 0 {
		return "", ErrSignatureImageInvalid
	}
	if len(data) > SignatureImageMaxBytes {
		return "", ErrSignatureImageTooLarge
	}
	if !signatureImageTypeAllowed(http.DetectContentType(data)) {
		return "", ErrSignatureImageInvalid
	}
	data = CompressSignatureImage(data)
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	dir := s.SignatureImagesDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	dst := filepath.Join(dir, hash)
	if fi, err := os.Stat(dst); err == nil && fi.Size() == int64(len(data)) {
		return hash, nil
	}
	tmp, err := os.CreateTemp(dir, ".sig-img-*")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return "", err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return "", err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return "", err
	}
	if err := os.Rename(tmpName, dst); err != nil {
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("保存签名图片失败: %w", err)
	}
	return hash, nil
}

// ReadSignatureImage 读取设置目录中的签名图片及其 MIME 类型。
func (s *Store) ReadSignatureImage(hash string) ([]byte, string, bool) {
	if s == nil {
		return nil, "", false
	}
	clean := strings.ToLower(strings.TrimSpace(hash))
	if !ValidSignatureImageHash(clean) {
		return nil, "", false
	}
	path := filepath.Join(s.SignatureImagesDir(), clean)
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return nil, "", false
	}
	ct := http.DetectContentType(data)
	if !signatureImageTypeAllowed(ct) {
		return nil, "", false
	}
	return data, ct, true
}

// SignatureImagePath 返回签名图片的文件路径；文件不存在时 ok 为 false。
func (s *Store) SignatureImagePath(hash string) (string, string, bool) {
	data, ct, ok := s.ReadSignatureImage(hash)
	if !ok {
		return "", "", false
	}
	_ = data
	return filepath.Join(s.SignatureImagesDir(), strings.ToLower(strings.TrimSpace(hash))), ct, true
}

// CleanupSignatureImages 删除 keep 中未包含的签名图片文件。
func (s *Store) CleanupSignatureImages(keep map[string]bool) error {
	if s == nil {
		return nil
	}
	dir := s.SignatureImagesDir()
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var firstErr error
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".sig-img-") {
			_ = os.Remove(filepath.Join(dir, name))
			continue
		}
		if !ValidSignatureImageHash(name) || keep[name] {
			continue
		}
		if err := os.Remove(filepath.Join(dir, name)); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
