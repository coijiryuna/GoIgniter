package system

import (
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

// ImageManipulator provides image manipulation functions.
type ImageManipulator struct{}

// NewImageManipulator creates a new image manipulator.
func NewImageManipulator() *ImageManipulator {
	return &ImageManipulator{}
}

// Resize resizes an image to the given dimensions.
func (m *ImageManipulator) Resize(src image.Image, width, height int) image.Image {
	bounds := src.Bounds()
	srcWidth := bounds.Dx()
	srcHeight := bounds.Dy()

	// Calculate scale
	scaleX := float64(width) / float64(srcWidth)
	scaleY := float64(height) / float64(srcHeight)
	scale := scaleX
	if scaleY < scaleX {
		scale = scaleY
	}

	newWidth := int(float64(srcWidth) * scale)
	newHeight := int(float64(srcHeight) * scale)

	dst := image.NewRGBA(image.Rect(0, 0, newWidth, newHeight))
	draw.Draw(dst, dst.Bounds(), src, bounds.Min, draw.Src)

	return dst
}

// ResizeToWidth resizes an image to a specific width, maintaining aspect ratio.
func (m *ImageManipulator) ResizeToWidth(src image.Image, width int) image.Image {
	bounds := src.Bounds()
	srcWidth := bounds.Dx()
	srcHeight := bounds.Dy()

	scale := float64(width) / float64(srcWidth)
	newHeight := int(float64(srcHeight) * scale)

	return m.Resize(src, width, newHeight)
}

// ResizeToHeight resizes an image to a specific height, maintaining aspect ratio.
func (m *ImageManipulator) ResizeToHeight(src image.Image, height int) image.Image {
	bounds := src.Bounds()
	srcWidth := bounds.Dx()
	srcHeight := bounds.Dy()

	scale := float64(height) / float64(srcHeight)
	newWidth := int(float64(srcWidth) * scale)

	return m.Resize(src, newWidth, height)
}

// Crop crops an image to the given rectangle.
func (m *ImageManipulator) Crop(src image.Image, x, y, width, height int) image.Image {
	bounds := src.Bounds()
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	if x+width > bounds.Dx() {
		width = bounds.Dx() - x
	}
	if y+height > bounds.Dy() {
		height = bounds.Dy() - y
	}

	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(dst, dst.Bounds(), src, image.Point{x + bounds.Min.X, y + bounds.Min.Y}, draw.Src)

	return dst
}

// CenterCrop crops an image to the given dimensions from the center.
func (m *ImageManipulator) CenterCrop(src image.Image, width, height int) image.Image {
	bounds := src.Bounds()
	srcWidth := bounds.Dx()
	srcHeight := bounds.Dy()

	x := (srcWidth - width) / 2
	y := (srcHeight - height) / 2

	return m.Crop(src, x, y, width, height)
}

// Rotate rotates an image by the given degrees (0, 90, 180, 270).
func (m *ImageManipulator) Rotate(src image.Image, degrees int) image.Image {
	bounds := src.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()

	switch degrees % 360 {
	case 90:
		dst := image.NewRGBA(image.Rect(0, 0, height, width))
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				dst.Set(height-1-y, x, src.At(x+bounds.Min.X, y+bounds.Min.Y))
			}
		}
		return dst
	case 180:
		dst := image.NewRGBA(image.Rect(0, 0, width, height))
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				dst.Set(width-1-x, height-1-y, src.At(x+bounds.Min.X, y+bounds.Min.Y))
			}
		}
		return dst
	case 270:
		dst := image.NewRGBA(image.Rect(0, 0, height, width))
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				dst.Set(y, width-1-x, src.At(x+bounds.Min.X, y+bounds.Min.Y))
			}
		}
		return dst
	default:
		return src
	}
}

// FlipHorizontal flips an image horizontally.
func (m *ImageManipulator) FlipHorizontal(src image.Image) image.Image {
	bounds := src.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()

	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			dst.Set(width-1-x, y, src.At(x+bounds.Min.X, y+bounds.Min.Y))
		}
	}
	return dst
}

// FlipVertical flips an image vertically.
func (m *ImageManipulator) FlipVertical(src image.Image) image.Image {
	bounds := src.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()

	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			dst.Set(x, height-1-y, src.At(x+bounds.Min.X, y+bounds.Min.Y))
		}
	}
	return dst
}

// Grayscale converts an image to grayscale.
func (m *ImageManipulator) Grayscale(src image.Image) image.Image {
	bounds := src.Bounds()
	dst := image.NewGray(bounds)
	draw.Draw(dst, bounds, src, bounds.Min, draw.Src)
	return dst
}

// LoadImage loads an image from a file.
func LoadImage(path string) (image.Image, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	img, _, err := image.Decode(file)
	if err != nil {
		return nil, err
	}
	return img, nil
}

// SaveImage saves an image to a file.
func SaveImage(img image.Image, path string, quality int) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".jpg", ".jpeg":
		if quality == 0 {
			quality = 90
		}
		return jpeg.Encode(file, img, &jpeg.Options{Quality: quality})
	case ".png":
		return png.Encode(file, img)
	default:
		return fmt.Errorf("unsupported image format: %s", ext)
	}
}

// ImageInfo returns information about an image.
type ImageInfo struct {
	Width  int
	Height int
	Format string
}

// GetImageInfo returns information about an image file.
func GetImageInfo(path string) (*ImageInfo, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	config, format, err := image.DecodeConfig(file)
	if err != nil {
		return nil, err
	}

	return &ImageInfo{
		Width:  config.Width,
		Height: config.Height,
		Format: format,
	}, nil
}

// DefaultImageManipulator is the global image manipulator.
var DefaultImageManipulator = NewImageManipulator()

// ResizeImage is a convenience function.
func ResizeImage(src image.Image, width, height int) image.Image {
	return DefaultImageManipulator.Resize(src, width, height)
}

// CropImage is a convenience function.
func CropImage(src image.Image, x, y, width, height int) image.Image {
	return DefaultImageManipulator.Crop(src, x, y, width, height)
}