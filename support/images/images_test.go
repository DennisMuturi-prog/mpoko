package images_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"app/support/images"
)

// Minimal valid 1x1 lossless WebP (VP8L).
var sampleWebP = []byte{
	'R', 'I', 'F', 'F', 0x1a, 0x00, 0x00, 0x00,
	'W', 'E', 'B', 'P', 'V', 'P', '8', 'L',
	0x0d, 0x00, 0x00, 0x00, 0x2f, 0x00, 0x00, 0x00,
	0x10, 0x07, 0x10, 0x11, 0x11, 0x88, 0x88, 0xfe,
	0x07, 0x00,
}

func makeJPEGWithEXIF(t *testing.T, secret string) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			img.Set(x, y, color.RGBA{R: 220, G: 60, B: 90, A: 255})
		}
	}

	var plain bytes.Buffer
	if err := jpeg.Encode(&plain, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}

	raw := plain.Bytes()
	payload := append([]byte("Exif\x00\x00"), []byte(secret)...)
	segLen := uint16(len(payload) + 2)

	var out bytes.Buffer
	out.Write(raw[:2]) // SOI 0xFF 0xD8
	out.Write([]byte{0xFF, 0xE1})
	_ = binary.Write(&out, binary.BigEndian, segLen)
	out.Write(payload)
	out.Write(raw[2:])

	return out.Bytes()
}

func makePNG(t *testing.T) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 12, 12))
	img.Set(0, 0, color.RGBA{R: 40, G: 180, B: 120, A: 255})

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}

	return buf.Bytes()
}

func TestSanitizeStripsEXIFAndSupportsJPEG_PNG_WebP(t *testing.T) {
	exifJPEG := makeJPEGWithEXIF(t, "GPS_SECRET_COORDS")
	if !bytes.Contains(exifJPEG, []byte{0xFF, 0xE1}) || !bytes.Contains(exifJPEG, []byte("GPS_SECRET_COORDS")) {
		t.Fatal("test fixture missing EXIF APP1 payload")
	}

	processedJPEG, err := images.Sanitize(exifJPEG)
	if err != nil {
		t.Fatalf("sanitize jpeg: %v", err)
	}
	if processedJPEG.MimeType != "image/jpeg" || processedJPEG.Extension != "jpg" {
		t.Errorf("jpeg output = (%q, %q), want (image/jpeg, jpg)", processedJPEG.MimeType, processedJPEG.Extension)
	}
	if bytes.Contains(processedJPEG.Bytes, []byte{0xFF, 0xE1}) {
		t.Error("sanitized jpeg still contains APP1 (0xFFE1) segment")
	}
	if bytes.Contains(processedJPEG.Bytes, []byte("Exif")) || bytes.Contains(processedJPEG.Bytes, []byte("GPS_SECRET_COORDS")) {
		t.Error("sanitized jpeg still contains EXIF/GPS payload")
	}
	if _, err := jpeg.Decode(bytes.NewReader(processedJPEG.Bytes)); err != nil {
		t.Fatalf("sanitized jpeg does not decode: %v", err)
	}

	processedPNG, err := images.Sanitize(makePNG(t))
	if err != nil {
		t.Fatalf("sanitize png: %v", err)
	}
	if processedPNG.MimeType != "image/png" || processedPNG.Extension != "png" {
		t.Errorf("png output = (%q, %q), want (image/png, png)", processedPNG.MimeType, processedPNG.Extension)
	}
	if _, err := png.Decode(bytes.NewReader(processedPNG.Bytes)); err != nil {
		t.Fatalf("sanitized png does not decode: %v", err)
	}

	processedWebP, err := images.Sanitize(sampleWebP)
	if err != nil {
		t.Fatalf("sanitize webp: %v", err)
	}
	if processedWebP.MimeType != "image/jpeg" || processedWebP.Extension != "jpg" {
		t.Errorf("webp output = (%q, %q), want (image/jpeg, jpg)", processedWebP.MimeType, processedWebP.Extension)
	}
	if _, err := jpeg.Decode(bytes.NewReader(processedWebP.Bytes)); err != nil {
		t.Fatalf("re-encoded webp does not decode as jpeg: %v", err)
	}
}

func TestSanitizeRejectsInvalidAndOversizedUploads(t *testing.T) {
	if _, err := images.Sanitize([]byte("not an image at all")); !errors.Is(err, images.ErrUnsupportedImageType) {
		t.Errorf("plain text error = %v, want ErrUnsupportedImageType", err)
	}

	oversized := make([]byte, images.MaxUploadBytes+1)
	copy(oversized, []byte{0xFF, 0xD8, 0xFF})
	if _, err := images.Sanitize(oversized); !errors.Is(err, images.ErrImageTooLarge) {
		t.Errorf("oversized error = %v, want ErrImageTooLarge", err)
	}
}
