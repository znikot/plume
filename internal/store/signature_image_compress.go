package store

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"

	"golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

const (
	signatureImageCompressThreshold = 700 << 10
	signatureImageMaxDimension      = 1920
)

// CompressSignatureImage 按写信编辑器的策略压缩签名图片：GIF 和不超过 700 KiB 的图片保持原样，
// 更大的图片最长边缩放到 1920 像素以内并重新编码。带透明像素的图片保持 PNG，避免丢失透明背景。
// 无法解码或压缩后没有变小时返回原始数据。
func CompressSignatureImage(data []byte) []byte {
	if len(data) <= signatureImageCompressThreshold {
		return data
	}
	ct := http.DetectContentType(data)
	if ct == "image/gif" || !signatureImageTypeAllowed(ct) {
		return data
	}
	img, err := decodeSignatureImage(data, ct)
	if err != nil || img == nil {
		return data
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return data
	}
	resized := false
	if w > signatureImageMaxDimension || h > signatureImageMaxDimension {
		scale := float64(signatureImageMaxDimension) / float64(w)
		if h > w {
			scale = float64(signatureImageMaxDimension) / float64(h)
		}
		nw := max(1, int(float64(w)*scale+0.5))
		nh := max(1, int(float64(h)*scale+0.5))
		dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
		draw.CatmullRom.Scale(dst, dst.Bounds(), img, bounds, draw.Over, nil)
		img = dst
		resized = true
	}

	var buf bytes.Buffer
	if imageHasTransparency(img) {
		if err := png.Encode(&buf, img); err != nil {
			return data
		}
	} else if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 88}); err != nil {
		return data
	}
	if buf.Len() == 0 {
		return data
	}
	if imageHasTransparency(img) {
		if buf.Len() < len(data) {
			return buf.Bytes()
		}
		return data
	}
	if float64(buf.Len()) < float64(len(data))*0.85 {
		return buf.Bytes()
	}
	if resized {
		var pngBuf bytes.Buffer
		if err := png.Encode(&pngBuf, img); err == nil && pngBuf.Len() < len(data) {
			return pngBuf.Bytes()
		}
	}
	return data
}

func decodeSignatureImage(data []byte, contentType string) (image.Image, error) {
	r := bytes.NewReader(data)
	switch contentType {
	case "image/webp":
		return webp.Decode(r)
	case "image/bmp":
		return bmp.Decode(r)
	default:
		img, _, err := image.Decode(r)
		return img, err
	}
}

func imageHasTransparency(img image.Image) bool {
	if opaque, ok := img.(interface{ Opaque() bool }); ok {
		return !opaque.Opaque()
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			_, _, _, a := img.At(x, y).RGBA()
			if a != 0xffff {
				return true
			}
		}
	}
	return false
}
