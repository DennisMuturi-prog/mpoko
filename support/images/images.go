package images

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"

	"golang.org/x/image/webp"
)

const (
	MaxUploadBytes = 8 << 20
	MinDimension   = 1
	MaxDimension   = 8192
	MaxPixels      = 40_000_000
	JPEGQuality    = 88
)

var (
	ErrImageTooLarge           = errors.New("images: file exceeds 8 MB limit")
	ErrUnsupportedImageType    = errors.New("images: only JPEG, PNG, and WebP images are supported")
	ErrInvalidImage            = errors.New("images: file is not a valid image")
	ErrImageDimensionsExceeded = errors.New("images: image dimensions exceed allowed limits")
)

type ProcessedImage struct {
	Bytes     []byte
	MimeType  string
	Extension string
	Width     int
	Height    int
}

func Sanitize(raw []byte) (ProcessedImage, error) {
	if len(raw) == 0 {
		return ProcessedImage{}, ErrInvalidImage
	}
	if len(raw) > MaxUploadBytes {
		return ProcessedImage{}, ErrImageTooLarge
	}

	mimeType, ok := detectSupportedMIME(raw)
	if !ok {
		return ProcessedImage{}, ErrUnsupportedImageType
	}

	cfg, err := decodeConfig(raw, mimeType)
	if err != nil {
		return ProcessedImage{}, fmt.Errorf("%w: %w", ErrInvalidImage, err)
	}
	if cfg.Width < MinDimension || cfg.Height < MinDimension {
		return ProcessedImage{}, ErrInvalidImage
	}
	if cfg.Width > MaxDimension || cfg.Height > MaxDimension || int64(cfg.Width)*int64(cfg.Height) > MaxPixels {
		return ProcessedImage{}, ErrImageDimensionsExceeded
	}

	img, err := decodeImage(raw, mimeType)
	if err != nil {
		return ProcessedImage{}, fmt.Errorf("%w: %w", ErrInvalidImage, err)
	}

	// Re-encoding from decoded pixels guarantees EXIF, GPS, XMP, and IPTC metadata are completely removed.
	var out bytes.Buffer
	outMime := "image/jpeg"
	outExt := "jpg"

	if mimeType == "image/png" {
		if err := png.Encode(&out, img); err != nil {
			return ProcessedImage{}, fmt.Errorf("encode png: %w", err)
		}
		outMime = "image/png"
		outExt = "png"
	} else {
		if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: JPEGQuality}); err != nil {
			return ProcessedImage{}, fmt.Errorf("encode jpeg: %w", err)
		}
	}

	bounds := img.Bounds()
	return ProcessedImage{
		Bytes:     out.Bytes(),
		MimeType:  outMime,
		Extension: outExt,
		Width:     bounds.Dx(),
		Height:    bounds.Dy(),
	}, nil
}

func StoragePath(profileID int64, ext string) string {
	return fmt.Sprintf("gallery/%d/%s.%s", profileID, newUUIDv4(), ext)
}

func detectSupportedMIME(raw []byte) (string, bool) {
	if len(raw) >= 3 && raw[0] == 0xFF && raw[1] == 0xD8 && raw[2] == 0xFF {
		return "image/jpeg", true
	}
	if bytes.HasPrefix(raw, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		return "image/png", true
	}
	if len(raw) >= 12 && bytes.Equal(raw[0:4], []byte("RIFF")) && bytes.Equal(raw[8:12], []byte("WEBP")) {
		return "image/webp", true
	}

	return "", false
}

func decodeConfig(raw []byte, mimeType string) (image.Config, error) {
	reader := bytes.NewReader(raw)
	switch mimeType {
	case "image/jpeg":
		return jpeg.DecodeConfig(reader)
	case "image/png":
		return png.DecodeConfig(reader)
	case "image/webp":
		return webp.DecodeConfig(reader)
	default:
		return image.Config{}, ErrUnsupportedImageType
	}
}

func decodeImage(raw []byte, mimeType string) (image.Image, error) {
	reader := bytes.NewReader(raw)
	switch mimeType {
	case "image/jpeg":
		return jpeg.Decode(reader)
	case "image/png":
		return png.Decode(reader)
	case "image/webp":
		return webp.Decode(reader)
	default:
		return nil, ErrUnsupportedImageType
	}
}

func newUUIDv4() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80

	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
