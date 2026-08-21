package render

import (
	. "github.com/alexa-infra/rayme/math"
	"math"
)

var noColor = Vec3{X: 0, Y: 0, Z: 0}

type ScatterRecord struct {
	specular    Ray
	isSpecular  bool
	attenuation Vec3
	pdf         float64
}

type Material interface {
	Scatter(r Ray, rec HitRecord, rng *RandExt) (bool, ScatterRecord)
	Emitted(u, v float64, p Point3) Vec3
	ScatteringPDF(r Ray, rec HitRecord, scattered Ray) float64
	// BSDFCosine returns f(wo,wi)*cos(theta_i), the BRDF value at the given
	// incoming ray / scattered direction weighted by the cosine term. It is
	// used for next-event estimation, where the light direction is chosen by
	// sampling the light rather than the material's own Scatter. Specular
	// materials (which are never explicitly light-sampled) return zero.
	BSDFCosine(r Ray, rec HitRecord, scattered Ray) Vec3
	// Alpha returns the material's opacity at a uv coordinate, in [0,1].
	// Triangle.hit alpha-tests against this to cut out fully transparent
	// texture regions (e.g. a feather sprite's background) so rays pass
	// through them instead of hitting an opaque surface. Materials with no
	// notion of transparency return != 0
	GetAlpha(u, v float64) uint8
	HasAlpha() bool
}

type materialNoPdf struct{}

func (this *materialNoPdf) ScatteringPDF(r Ray, rec HitRecord, scattered Ray) float64 {
	return 0.0
}

func (this *materialNoPdf) BSDFCosine(r Ray, rec HitRecord, scattered Ray) Vec3 {
	return noColor
}

func (this *materialNoPdf) GetAlpha(u, v float64) uint8 {
	return 255
}

func (this *materialNoPdf) HasAlpha() bool {
	return false
}

func (this *materialNoPdf) Emitted(u, v float64, p Point3) Vec3 {
	return noColor
}

type Lambertian struct {
	albedo Texture
}

func MakeLambertianSolidColor(albedo Vec3) *Lambertian {
	t := MakeSolidColor(albedo)
	return &Lambertian{t}
}

func MakeLambertianTexture(t Texture) *Lambertian {
	return &Lambertian{t}
}

func (this *Lambertian) Scatter(r Ray, rec HitRecord, rng *RandExt) (bool, ScatterRecord) {
	onb := BuildOnbFromW(rec.n)
	dir := onb.Local(rng.RandomCosineDirection())
	scattered := MakeRayFromDirection(rec.p, dir, r.Time)
	attenuation := this.albedo.GetValue(rec.u, rec.v, rec.p)
	pdf := Dot(onb.W, scattered.Direction) / math.Pi
	return true, ScatterRecord{scattered, false, attenuation, pdf}
}

func (this *Lambertian) ScatteringPDF(r Ray, rec HitRecord, scattered Ray) float64 {
	cosine := Dot(rec.n, scattered.Direction)
	if cosine < 0 {
		return 0
	}
	return cosine / math.Pi
}

func (this *Lambertian) BSDFCosine(r Ray, rec HitRecord, scattered Ray) Vec3 {
	cosine := Dot(rec.n, scattered.Direction.Normalize())
	if cosine < 0 {
		return noColor
	}
	albedo := this.albedo.GetValue(rec.u, rec.v, rec.p)
	return albedo.Mul(cosine / math.Pi)
}

func (this *Lambertian) Emitted(u, v float64, p Point3) Vec3 {
	return noColor
}

func (this *Lambertian) HasAlpha() bool {
	return this.albedo.HasAlpha()
}

func (this *Lambertian) GetAlpha(u, v float64) uint8 {
	return this.albedo.GetAlpha(u, v)
}

func reflect(v, n Vec3) Vec3 {
	dot := Dot(v, n)
	return v.Add(n.Mul(-2.0 * dot))
}

type Metal struct {
	albedo Vec3
	fuzz   float64
	materialNoPdf
}

func MakeMetal(albedo Vec3, fuzz float64) *Metal {
	return &Metal{albedo, fuzz, materialNoPdf{}}
}

func (this *Metal) Scatter(r Ray, rec HitRecord, rng *RandExt) (bool, ScatterRecord) {
	fuzz := rng.RandomInUnitSphere().Mul(this.fuzz)
	reflected := reflect(r.Direction, rec.n).Add(fuzz)
	scattered := MakeRayFromDirection(rec.p, reflected, r.Time)
	return Dot(scattered.Direction, rec.n) > 0, ScatterRecord{scattered, true, this.albedo, 0.0}
}

func (this *Metal) Emitted(u, v float64, p Point3) Vec3 {
	return noColor
}

// Glossy is a physically-based microfacet material using the GGX
// (Trowbridge-Reitz) normal distribution, Smith masking-shadowing, and
// Schlick's Fresnel approximation. albedo is the Fresnel reflectance at
// normal incidence (F0): near-white for metals tinted by their color, or a
// low, achromatic value like (0.04,0.04,0.04) for dielectrics. roughness in
// [0,1] controls the size of the specular lobe (0 = mirror-like, 1 = very
// broad).
type Glossy struct {
	albedo    Vec3
	roughness float64
}

func MakeGlossy(albedo Vec3, roughness float64) *Glossy {
	return &Glossy{albedo, Clamp(roughness, 0.0, 1.0)}
}

// alpha is the GGX roughness parameter (alpha = roughness^2, the usual
// "remap for perceptual linearity" convention). It's floored above zero so
// the distribution and pdf never divide by zero for a perfect mirror.
func (this *Glossy) alpha() float64 {
	r := max(this.roughness, 1e-3)
	return r * r
}

// ggxD evaluates the GGX/Trowbridge-Reitz normal distribution function.
func ggxD(alpha, nDotH float64) float64 {
	a2 := alpha * alpha
	d := nDotH*nDotH*(a2-1.0) + 1.0
	return a2 / (math.Pi * d * d)
}

// smithG1 is Smith's masking/shadowing term for a single direction, using
// the GGX-matched (Schlick-Beckmann, k=alpha/2) approximation for direct
// lighting.
func smithG1(alpha, nDotX float64) float64 {
	k := alpha / 2.0
	return nDotX / (nDotX*(1.0-k) + k)
}

func smithG(alpha, nDotV, nDotL float64) float64 {
	return smithG1(alpha, nDotV) * smithG1(alpha, nDotL)
}

func fresnelSchlick(f0 Vec3, cosTheta float64) Vec3 {
	t := math.Pow(Clamp(1.0-cosTheta, 0.0, 1.0), 5)
	white := Vec3{X: 1, Y: 1, Z: 1}
	return f0.Add(white.Sub(f0).Mul(t))
}

// halfVectorTerms returns the shared cosines needed to evaluate the GGX BRDF
// and its pdf, derived from the view/light directions and their half vector.
// ok is false whenever either direction is below the surface.
func (this *Glossy) halfVectorTerms(r Ray, rec HitRecord, scattered Ray) (nDotV, nDotL, nDotH, vDotH float64, ok bool) {
	v := r.Direction.Normalize().Mul(-1.0)
	l := scattered.Direction.Normalize()
	nDotV = Dot(rec.n, v)
	nDotL = Dot(rec.n, l)
	if nDotV <= 0 || nDotL <= 0 {
		return nDotV, nDotL, nDotH, vDotH, false
	}
	h := v.Add(l).Normalize()
	nDotH = Dot(rec.n, h)
	vDotH = Dot(v, h)
	return nDotV, nDotL, nDotH, vDotH, true
}

func (this *Glossy) Scatter(r Ray, rec HitRecord, rng *RandExt) (bool, ScatterRecord) {
	alpha := this.alpha()
	onb := BuildOnbFromW(rec.n)

	// Sample a microfacet normal h from the GGX distribution (spherical-cap
	// importance sampling of D(h)), then reflect the view direction about it
	// to get the scattered light direction.
	u1 := rng.Between(0.0, 1.0)
	u2 := rng.Between(0.0, 1.0)
	cosTheta := math.Sqrt((1.0 - u1) / (1.0 + (alpha*alpha-1.0)*u1))
	sinTheta := math.Sqrt(max(0.0, 1.0-cosTheta*cosTheta))
	phi := 2.0 * math.Pi * u2
	hLocal := Vec3{X: sinTheta * math.Cos(phi), Y: sinTheta * math.Sin(phi), Z: cosTheta}
	h := onb.Local(hLocal)

	l := reflect(r.Direction.Normalize(), h)
	scattered := MakeRayFromDirection(rec.p, l, r.Time)

	pdf := this.ScatteringPDF(r, rec, scattered)
	if pdf <= 0 {
		return false, ScatterRecord{scattered, false, noColor, 0.0}
	}
	attenuation := this.BSDFCosine(r, rec, scattered).Mul(1.0 / pdf)
	return true, ScatterRecord{scattered, false, attenuation, pdf}
}

// ScatteringPDF is the pdf of the direction sampled in Scatter: the GGX
// distribution sampled over half vectors h, changed to a measure over
// directions l via the reflection Jacobian 1/(4*dot(v,h)).
func (this *Glossy) ScatteringPDF(r Ray, rec HitRecord, scattered Ray) float64 {
	alpha := this.alpha()
	_, _, nDotH, vDotH, ok := this.halfVectorTerms(r, rec, scattered)
	if !ok || vDotH <= 0 {
		return 0.0
	}
	return ggxD(alpha, nDotH) * nDotH / (4.0 * vDotH)
}

// BSDFCosine evaluates the Cook-Torrance microfacet BRDF (GGX distribution,
// Smith masking-shadowing, Schlick Fresnel), weighted by the cosine term.
func (this *Glossy) BSDFCosine(r Ray, rec HitRecord, scattered Ray) Vec3 {
	alpha := this.alpha()
	nDotV, nDotL, nDotH, vDotH, ok := this.halfVectorTerms(r, rec, scattered)
	if !ok {
		return noColor
	}
	d := ggxD(alpha, nDotH)
	g := smithG(alpha, nDotV, nDotL)
	f := fresnelSchlick(this.albedo, vDotH)
	specular := f.Mul(d * g / (4.0 * nDotV * nDotL))
	return specular.Mul(nDotL)
}

func (this *Glossy) Emitted(u, v float64, p Point3) Vec3 {
	return noColor
}

func (this *Glossy) GetAlpha(u, v float64) uint8 {
	return 255
}

func (this *Glossy) HasAlpha() bool {
	return false
}

func refract(uv Vec3, n Vec3, angleFrac float64) Vec3 {
	cosTheta := min(Dot(uv.Mul(-1.0), n), 1.0)
	perp := uv.Add(n.Mul(cosTheta)).Mul(angleFrac)
	parallel := n.Mul(-math.Sqrt(1.0 - perp.Length2()))
	return perp.Add(parallel)
}

func reflectance(cosine float64, refIdx float64) float64 {
	r0 := (1.0 - refIdx) / (1.0 + refIdx)
	r0 = r0 * r0
	return r0 + (1-r0)*math.Pow(1-cosine, 5)
}

type Dielectric struct {
	ri float64 // Index of refraction
	materialNoPdf
}

func MakeDielectric(ri float64) *Dielectric {
	return &Dielectric{ri, materialNoPdf{}}
}

func (this *Dielectric) Scatter(r Ray, rec HitRecord, rng *RandExt) (bool, ScatterRecord) {
	attenuation := Vec3{X: 1.0, Y: 1.0, Z: 1.0}
	ratio := this.ri
	if rec.frontFace {
		ratio = 1.0 / this.ri
	}
	unitDirection := r.Direction.Normalize()
	cosTheta := min(Dot(unitDirection.Mul(-1.0), rec.n), 1.0)
	sinTheta := math.Sqrt(1.0 - cosTheta*cosTheta)
	cannotRefract := ratio*sinTheta > 1.0
	var dir Vec3
	if cannotRefract || reflectance(cosTheta, ratio) > rng.Between(0.0, 1.0) {
		dir = reflect(unitDirection, rec.n)
	} else {
		dir = refract(unitDirection, rec.n, ratio)
	}
	scattered := MakeRayFromDirection(rec.p, dir, r.Time)
	return true, ScatterRecord{scattered, true, attenuation, 0.0}
}

func (this *Dielectric) Emitted(u, v float64, p Point3) Vec3 {
	return noColor
}

type DiffuseLight struct {
	emit Texture
	materialNoPdf
}

func MakeDiffuseLightFromTexture(emit Texture) *DiffuseLight {
	return &DiffuseLight{emit, materialNoPdf{}}
}

func MakeDiffuseLightFromColor(c Vec3) *DiffuseLight {
	tex := MakeSolidColor(c)
	return &DiffuseLight{tex, materialNoPdf{}}
}

func (this *DiffuseLight) Scatter(r Ray, rec HitRecord, rng *RandExt) (bool, ScatterRecord) {
	return false, ScatterRecord{r, false, Vec3{}, 0.0}
}

func (this *DiffuseLight) Emitted(u, v float64, p Point3) Vec3 {
	return this.emit.GetValue(u, v, p)
}

func (this *DiffuseLight) HasAlpha() bool {
	return this.emit.HasAlpha()
}

func (this *DiffuseLight) GetAlpha(u, v float64) uint8 {
	return this.emit.GetAlpha(u, v)
}

var (
	_ Material = (*DiffuseLight)(nil)
	_ Material = (*Dielectric)(nil)
	_ Material = (*Glossy)(nil)
	_ Material = (*Metal)(nil)
	_ Material = (*Lambertian)(nil)
)
