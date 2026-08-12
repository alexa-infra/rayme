package render

import (
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"

	. "github.com/alexa-infra/rayme/math"
)

type Texture interface {
	GetValue(u, v float64, p Point3) Vec3
}

// AlphaTexture is implemented by textures that carry per-pixel opacity, used
// for cutout transparency (e.g. a leaf/feather texture whose background is
// transparent). Textures that don't implement it are treated as fully
// opaque.
type AlphaTexture interface {
	GetAlpha(u, v float64) float64
}

type SolidColor struct {
	color Vec3
}

func (this *SolidColor) GetValue(u, v float64, p Point3) Vec3 {
	return this.color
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

type ImageTexture struct {
	img image.Image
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
	return &ImageTexture{img}, nil
}

// pixelAt maps a uv coordinate to integer image pixel coordinates. u/v == 1.0
// must map to the last valid pixel (size-1), not size: since image.Image.At
// returns the zero Color for out-of-bounds points (which decodes to a
// strong green for YCbCr-backed JPEGs), an unclamped size.X/size.Y index at
// a texture-tile seam shows up as a bogus green patch rather than an
// out-of-range panic.
func (this *ImageTexture) pixelAt(u, v float64) (int, int) {
	u = Clamp(u, 0.0, 1.0)
	v = 1.0 - Clamp(v, 0.0, 1.0)
	size := this.img.Bounds().Size()
	x := int(u * float64(size.X))
	if x >= size.X {
		x = size.X - 1
	}
	y := int(v * float64(size.Y))
	if y >= size.Y {
		y = size.Y - 1
	}
	return x, y
}

func (this *ImageTexture) GetValue(u, v float64, p Point3) Vec3 {
	x, y := this.pixelAt(u, v)
	// color.Color.RGBA() returns alpha-premultiplied channels, so a
	// fully-transparent pixel always reads back as black regardless of its
	// stored color; convert to non-premultiplied NRGBA first so cutout
	// textures (e.g. a feather sprite with a transparent background) don't
	// paint their edges black.
	c := color.NRGBAModel.Convert(this.img.At(x, y)).(color.NRGBA)
	scale := 1.0 / 255.0
	return Vec3{
		X: float64(c.R) * scale,
		Y: float64(c.G) * scale,
		Z: float64(c.B) * scale,
	}
}

// GetAlpha returns the texture's opacity at uv, in [0,1].
func (this *ImageTexture) GetAlpha(u, v float64) float64 {
	x, y := this.pixelAt(u, v)
	_, _, _, a := this.img.At(x, y).RGBA()
	return float64(a) / float64(0xffff)
}
