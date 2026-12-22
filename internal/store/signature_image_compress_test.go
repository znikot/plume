package store

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"testing"
)

func noisyPNG(t *testing.T, w, h int, transparent bool) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	rng := rand.New(rand.NewSource(7))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			a := uint8(255)
			if transparent && x < w/4 {
				a = 0
			}
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(rng.Intn(256)), G: uint8(rng.Intn(256)), B: uint8(rng.Intn(256)), A: a})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCompressSignatureImage(t *testing.T) {
	small := noisyPNG(t, 8, 8, false)
	if !bytes.Equal(CompressSignatureImage(small), small) {
		t.Fatal("不超过 700 KiB 的图片应保持原样")
	}

	large := noisyPNG(t, 2200, 900, false)
	if len(large) <= signatureImageCompressThreshold {
		t.Fatalf("测试图片应超过 700 KiB，实际=%d", len(large))
	}
	out := CompressSignatureImage(large)
	if len(out) >= len(large) {
		t.Fatalf("超过 700 KiB 的图片应被压缩，原始=%d 压缩后=%d", len(large), len(out))
	}
	img, format, err := image.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if format != "jpeg" {
		t.Fatalf("不透明图片应压缩为 JPEG，实际=%s", format)
	}
	if img.Bounds().Dx() > signatureImageMaxDimension || img.Bounds().Dy() > signatureImageMaxDimension {
		t.Fatalf("压缩后最长边应不超过 %d，实际=%v", signatureImageMaxDimension, img.Bounds())
	}

	alpha := noisyPNG(t, 2200, 900, true)
	alphaOut := CompressSignatureImage(alpha)
	_, format, err = image.Decode(bytes.NewReader(alphaOut))
	if err != nil {
		t.Fatal(err)
	}
	if format != "png" {
		t.Fatalf("带透明背景的图片应保持 PNG，实际=%s", format)
	}
	decoded, _, err := image.Decode(bytes.NewReader(alphaOut))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, a := decoded.At(2, 2).RGBA(); a == 0xffff {
		t.Fatal("压缩后应保留透明像素")
	}
}
