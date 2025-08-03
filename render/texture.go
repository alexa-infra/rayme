package render

import (
	. "github.com/alexa-infra/rayme/math"
	"image"
	_ "image/jpeg"
	"math"
	"os"
)

type Texture interface {
	GetValue(u, v float64, p *Point3) *Vec3
}

type solidColor struct {
	color *Vec3
}

var _ Texture = (*solidColor)(nil)

func (this *solidColor) GetValue(u, v float64, p *Point3) *Vec3 {
	return this.color
}

func MakeSolidColor(color *Vec3) Texture {
	return &solidColor{color}
}

type checkerTexture3d struct {
	scale     float64
	odd, even *Vec3
}

var _ Texture = (*checkerTexture3d)(nil)

func MakeCheckerTexture3d(scale float64, odd, even *Vec3) Texture {
	return &checkerTexture3d{scale, odd, even}
}

func (this *checkerTexture3d) GetValue(u, v float64, p *Point3) *Vec3 {
	a := math.Floor(p.X * this.scale)
	b := math.Floor(p.Y * this.scale)
	c := math.Floor(p.Z * this.scale)
	if math.Mod(math.Abs(a+b+c), 2.0) > 0.5 {
		return this.odd
	}
	return this.even
}

type checkerTexture2d struct {
	scale     float64
	odd, even *Vec3
}

var _ Texture = (*checkerTexture2d)(nil)

func MakeCheckerTexture2d(scale float64, odd, even *Vec3) Texture {
	return &checkerTexture2d{scale, odd, even}
}

func (this *checkerTexture2d) GetValue(u, v float64, p *Point3) *Vec3 {
	a := math.Floor(u * this.scale)
	b := math.Floor(v * this.scale)
	if math.Mod(math.Abs(a+b), 2.0) > 0.5 {
		return this.odd
	}
	return this.even
}

type noiseTexture struct {
	perlin *Perlin
	scale  float64
}

var _ Texture = (*noiseTexture)(nil)

func MakeNoiseTexture(scale float64, r *RandExt) Texture {
	return &noiseTexture{MakePerlin(r), scale}
}

func (this *noiseTexture) GetValue(u, v float64, p *Point3) *Vec3 {
	ps := p.Mul(this.scale).AsPoint3()
	noise := this.perlin.Turb(ps, 7)
	return &Vec3{noise, noise, noise}
}

type imageTexture struct {
	img image.Image
}

var _ Texture = (*imageTexture)(nil)

func MakeImageTexture(path string) (Texture, error) {
	reader, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	img, _, err := image.Decode(reader)
	if err != nil {
		return nil, err
	}
	return &imageTexture{img}, nil
}

func (this *imageTexture) GetValue(u, v float64, p *Point3) *Vec3 {
	u = Clamp(u, 0.0, 1.0)
	v = 1.0 - Clamp(v, 0.0, 1.0)
	size := this.img.Bounds().Size()
	x := int(u * float64(size.X))
	y := int(v * float64(size.Y))
	r, g, b, _ := this.img.At(x, y).RGBA()
	scale := 1.0 / float64(0xffff)
	return &Vec3{float64(r) * scale, float64(g) * scale, float64(b) * scale}
}
