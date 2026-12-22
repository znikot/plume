package store

import (
	"os"
	"path/filepath"
	"testing"
)

var sigTestPNG = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
	0x89, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0xf8, 0xcf, 0xc0, 0xf0,
	0x1f, 0x00, 0x05, 0x00, 0x01, 0xff, 0x89, 0x99, 0x3d, 0x1d, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45,
	0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
}

func TestSignatureImagesStoredInSettingsDir(t *testing.T) {
	dir := t.TempDir()
	st, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if st.SignatureImagesDir() != filepath.Join(dir, SignatureImagesDirName) {
		t.Fatalf("签名图片目录应位于设置目录下，实际=%s", st.SignatureImagesDir())
	}
	hash, err := st.SaveSignatureImage(sigTestPNG)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, SignatureImagesDirName, hash)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("签名图片文件应存在: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("签名图片文件权限应为 0600，实际=%o", info.Mode().Perm())
	}
	data, ct, ok := st.ReadSignatureImage(hash)
	if !ok || len(data) != len(sigTestPNG) || ct != "image/png" {
		t.Fatalf("应能按哈希读取签名图片，ok=%v ct=%s", ok, ct)
	}
	if _, _, ok := st.SignatureImagePath("../../prefs.json"); ok {
		t.Fatal("非法哈希不应读取到文件")
	}
	if _, err := st.SaveSignatureImage([]byte("<svg xmlns='http://www.w3.org/2000/svg'></svg>")); err == nil {
		t.Fatal("SVG 图片不应保存为签名图片")
	}
	if _, err := st.SaveSignatureImage(append(append([]byte{}, sigTestPNG[:8]...), make([]byte, SignatureImageMaxBytes)...)); err == nil {
		t.Fatal("超过单张上限的图片不应保存")
	}

	other := append(append([]byte{}, sigTestPNG...), 0)
	otherHash, err := st.SaveSignatureImage(other)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.CleanupSignatureImages(map[string]bool{hash: true}); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := st.ReadSignatureImage(hash); !ok {
		t.Fatal("仍被引用的签名图片不应被清理")
	}
	if _, _, ok := st.ReadSignatureImage(otherHash); ok {
		t.Fatal("不再被引用的签名图片应被清理")
	}
}

func TestAccountSignatureHTMLFields(t *testing.T) {
	legacy := AccountSignature{Enabled: true, Text: "Alex"}
	if legacy.IsHTML() || !legacy.HasContent() {
		t.Fatal("旧版纯文本签名应兼容")
	}
	img := AccountSignature{Format: SignatureFormatHTML, HTML: `<img src="plume-img://abc">`}
	if !img.IsHTML() || !img.HasContent() {
		t.Fatal("只有图片的 HTML 签名应视为已配置")
	}
}
