package render

import (
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"

	. "github.com/alexa-infra/rayme/math"
)

type Texture interface {
	GetValue(u, v float64, p Point3) Vec3
	HasAlpha() bool
	GetAlpha(u, v float64) uint8
}

type SolidColor struct {
	color Vec3
}

func (this *SolidColor) GetValue(u, v float64, p Point3) Vec3 {
	return this.color
}

func (this *SolidColor) HasAlpha() bool {
	return false
}

func (this *SolidColor) GetAlpha(u, v float64) uint8 {
	return 255
}

func MakeSolidColor(color Vec3) *SolidColor {
	return &SolidColor{color}
}

type CheckerTexture3d struct {
	scale     float64
	odd, even Vec3
}

func MakeCheckerTexture3d(scale float64, odd, even Vec3) *CheckerTexture3d {
	return &CheckerTexture3d{scale, odd, even}
}

func (this *CheckerTexture3d) GetValue(u, v float64, p Point3) Vec3 {
	a := math.Floor(p.X * this.scale)
	b := math.Floor(p.Y * this.scale)
	c := math.Floor(p.Z * this.scale)
	if math.Mod(math.Abs(a+b+c), 2.0) > 0.5 {
		return this.odd
	}
	return this.even
}

func (this *CheckerTexture3d) HasAlpha() bool {
	return false
}

func (this *CheckerTexture3d) GetAlpha(u, v float64) uint8 {
	return 255
}

type CheckerTexture2d struct {
	scale     float64
	odd, even Vec3
}

func MakeCheckerTexture2d(scale float64, odd, even Vec3) *CheckerTexture2d {
	return &CheckerTexture2d{scale, odd, even}
}

func (this *CheckerTexture2d) GetValue(u, v float64, p Point3) Vec3 {
	a := math.Floor(u * this.scale)
	b := math.Floor(v * this.scale)
	if math.Mod(math.Abs(a+b), 2.0) > 0.5 {
		return this.odd
	}
	return this.even
}

func (this *CheckerTexture2d) HasAlpha() bool {
	return false
}

func (this *CheckerTexture2d) GetAlpha(u, v float64) uint8 {
	return 255
}

type NoiseTexture struct {
	perlin *Perlin
	scale  float64
}

func MakeNoiseTexture(scale float64, r *RandExt) *NoiseTexture {
	return &NoiseTexture{MakePerlin(r), scale}
}

func (this *NoiseTexture) GetValue(u, v float64, p Point3) Vec3 {
	ps := p.Mul(this.scale).AsPoint3()
	noise := this.perlin.Turb(ps, 7)
	return Vec3{X: noise, Y: noise, Z: noise}
}

func (this *NoiseTexture) HasAlpha() bool {
	return false
}

func (this *NoiseTexture) GetAlpha(u, v float64) uint8 {
	return 255
}

type Pixel struct {
	Color Vec3
	Alpha uint8
}

func imageToPixels(src image.Image) ([]Pixel, int, int, bool) {
	bounds := src.Bounds()
	w := bounds.Dx()
	h := bounds.Dy()

	// color.Color.RGBA() returns alpha-premultiplied channels, so a
	// fully-transparent pixel always reads back as black regardless of its
	// stored color; convert to non-premultiplied NRGBA first so cutout
	// textures (e.g. a feather sprite with a transparent background) don't
	// paint their edges black.
	nrgba := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(nrgba, nrgba.Bounds(), src, bounds.Min, draw.Src)

	pixels := make([]Pixel, w*h)

	hasAlpha := false
	for y := 0; y < h; y++ {
		row := nrgba.Pix[y*nrgba.Stride:]

		for x := 0; x < w; x++ {
			i := x * 4

			color := Vec3{
				X: float64(row[i+0]) / 255.0,
				Y: float64(row[i+1]) / 255.0,
				Z: float64(row[i+2]) / 255.0,
			}
			alpha := row[i+3]
			pixels[y*w+x] = Pixel{
				Color: color,
				Alpha: alpha,
			}
			if alpha != 255 {
				hasAlpha = true
			}
		}
	}

	return pixels, w, h, hasAlpha
}

type ImageTexture struct {
	Pixels  []Pixel
	Width   int
	Height  int
	IsAlpha bool
}

func MakeImageTexture(path string) (*ImageTexture, error) {
	reader, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	img, _, err := image.Decode(reader)
	if err != nil {
		return nil, err
	}
	pixels, w, h, hasAlpha := imageToPixels(img)
	return &ImageTexture{
		Pixels:  pixels,
		Width:   w,
		Height:  h,
		IsAlpha: hasAlpha,
	}, nil
}

// wrapRepeat tiles a texture coordinate into [0,1]. Values already in range
// are kept as is, so exactly 1.0 still maps to the last pixel, not the first.
func wrapRepeat(t float64) float64 {
	if t >= 0.0 && t <= 1.0 {
		return t
	}
	return t - math.Floor(t)
}

// pixelAt maps a uv coordinate to integer image pixel coordinates,
// repeating the texture outside [0,1]. u/v == 1.0
// must map to the last valid pixel (size-1), not size: since image.Image.At
// returns the zero Color for out-of-bounds points (which decodes to a
// strong green for YCbCr-backed JPEGs), an unclamped size.X/size.Y index at
// a texture-tile seam shows up as a bogus green patch rather than an
// out-of-range panic.
func (this *ImageTexture) pixelAt(u, v float64) (int, int) {
	u = wrapRepeat(u)
	v = 1.0 - wrapRepeat(v)
	x := int(u * float64(this.Width))
	if x >= this.Width {
		x = this.Width - 1
	}
	y := int(v * float64(this.Height))
	if y >= this.Height {
		y = this.Height - 1
	}
	return x, y
}

func (this *ImageTexture) GetValue(u, v float64, p Point3) Vec3 {
	x, y := this.pixelAt(u, v)
	return this.Pixels[y*this.Width+x].Color
}

func (this *ImageTexture) HasAlpha() bool {
	return this.IsAlpha
}

// GetAlpha returns the texture's opacity at uv, in [0,1].
func (this *ImageTexture) GetAlpha(u, v float64) uint8 {
	x, y := this.pixelAt(u, v)
	return this.Pixels[y*this.Width+x].Alpha
}

var (
	_ Texture = (*SolidColor)(nil)
	_ Texture = (*CheckerTexture2d)(nil)
	_ Texture = (*CheckerTexture3d)(nil)
	_ Texture = (*NoiseTexture)(nil)
	_ Texture = (*ImageTexture)(nil)
)
