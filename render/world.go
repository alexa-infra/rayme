package render

import (
	"fmt"
	. "github.com/alexa-infra/rayme/math"
	"math"
)

const (
	rrStartBounce = 16
	rrMinProb     = 0.3
)

// ClampMode selects which part of a sample's radiance is limited. Clamping
// suppresses fireflies, but it loses energy, so it biases the image darker.
type ClampMode int

const (
	// ClampNone leaves samples untouched: unbiased but noisy, for reference
	// renders.
	ClampNone ClampMode = iota
	// ClampIndirect limits only light that arrives after a second bounce, so
	// visible lights, their mirror reflections and direct lighting keep
	// their full brightness.
	ClampIndirect
	// ClampAll limits the whole sample, including lights seen directly.
	ClampAll
)

// RadianceClamp limits a sample's brightest channel to Max, scaling the other
// channels with it to preserve hue. Max is ignored for ClampNone.
type RadianceClamp struct {
	Mode ClampMode
	Max  float64
}

func (this RadianceClamp) apply(direct, indirect Vec3) Vec3 {
	switch this.Mode {
	case ClampIndirect:
		return direct.Add(clampRadiance(indirect, this.Max))
	case ClampAll:
		return clampRadiance(direct.Add(indirect), this.Max)
	default:
		return direct.Add(indirect)
	}
}

func clampRadiance(c Vec3, limit float64) Vec3 {
	m := c.MaxComponent()
	if m <= limit {
		return c
	}
	return c.Mul(limit / m)
}

// powerHeuristic combines two sampling techniques' pdfs (beta=2), giving
// lower variance than the balance heuristic when the techniques' pdfs are
// mismatched (e.g. a small bright light vs. a wide cosine lobe).
func powerHeuristic(a, b float64) float64 {
	a2 := a * a
	return a2 / (a2 + b*b)
}

type HitRecord struct {
	t         float64
	p         Point3
	n         Vec3
	frontFace bool
	Material
	u, v float64
}

func MakeHitRecord(ray Ray, root float64, point Point3, normal Vec3, material Material, u, v float64) HitRecord {
	frontFace := Dot(ray.Direction, normal) < 0
	if !frontFace {
		normal = normal.Mul(-1.0)
	}
	return HitRecord{root, point, normal, frontFace, material, u, v}
}

type Hittable interface {
	hit(r Ray, tMin, tMax float64) (bool, HitRecord)
	boundingBox(t0, t1 float64) (bool, Aabb)
	pdfValue(origin Point3, v Vec3) float64
	random(origin Point3, rng *RandExt) Vec3
}

// DirectLight is implemented by lights whose sampling distribution depends
// on the shading point or normal. Hittable's pdfValue/random pair remains
// the compatibility path for geometric area lights.
//
// Both methods use a normalized wi. pdfDirect must describe exactly the
// distribution used by sampleDirect, since it is also used to MIS-weight a
// BSDF-sampled ray at the next vertex.
type DirectLight interface {
	sampleDirect(origin Point3, normal Vec3, rng *RandExt) (wi Vec3, pdf float64)
	pdfDirect(origin Point3, normal Vec3, wi Vec3) float64
}

type hittableNoPdf struct{}

func (this *hittableNoPdf) pdfValue(origin Point3, v Vec3) float64 {
	return 0.0
}

func (this *hittableNoPdf) random(origin Point3, rng *RandExt) Vec3 {
	return Vec3{X: 1, Y: 0, Z: 0}
}

type Sphere struct {
	Center Point3
	Radius float64
	Material
}

func getSphereUv(p Vec3) (u, v float64) {
	theta := math.Acos(-p.Y)
	phi := math.Atan2(-p.Z, p.X) + math.Pi
	u = phi / (2.0 * math.Pi)
	v = theta / math.Pi
	return
}

func (this *Sphere) hit(ray Ray, tMin, tMax float64) (bool, HitRecord) {
	oc := GetDirection(this.Center, ray.Origin)
	a := Dot(ray.Direction, ray.Direction)
	h := Dot(oc, ray.Direction)
	c := Dot(oc, oc) - this.Radius*this.Radius
	discriminant := h*h - a*c
	if discriminant < 0 {
		return false, noHit
	}
	root1 := (-h - math.Sqrt(discriminant)) / a
	root2 := (-h + math.Sqrt(discriminant)) / a
	root := 0.0
	if root1 < tMin || root1 > tMax {
		if root2 >= tMin && root2 <= tMax {
			root = root2
		} else {
			return false, noHit
		}
	} else {
		if root2 >= tMin && root2 <= tMax {
			root = min(root1, root2)
		} else {
			root = root1
		}
	}
	hitPoint := ray.At(root)
	normal := GetDirection(this.Center, hitPoint).Mul(1.0 / this.Radius)
	u, v := getSphereUv(normal)
	return true, MakeHitRecord(ray, root, hitPoint, normal, this.Material, u, v)
}

func (this *Sphere) boundingBox(t0, t1 float64) (bool, Aabb) {
	r := math.Abs(this.Radius)
	radius := Vec3{X: r, Y: r, Z: r}
	aabb := Aabb{
		Min: this.Center.Move(radius.Mul(-1)),
		Max: this.Center.Move(radius),
	}
	return true, aabb
}

func (this *Sphere) pdfValue(origin Point3, v Vec3) float64 {
	hit, _ := this.hit(MakeRayFromDirection(origin, v, 0), 0.001, 10000)
	if !hit {
		return 0.0
	}
	distance2 := GetDirection(origin, this.Center).Length2()
	cosThetaMax := math.Sqrt(1 - this.Radius*this.Radius/distance2)
	solidAngle := 2 * math.Pi * (1 - cosThetaMax)
	return 1 / solidAngle
}

func (this *Sphere) random(origin Point3, rng *RandExt) Vec3 {
	dir := GetDirection(origin, this.Center)
	distance2 := dir.Length2()
	uvw := BuildOnbFromW(dir)
	return uvw.Local(rng.RandomToSphere(this.Radius, distance2))
}

type MovingSphere struct {
	Center0, Center1 Point3
	Radius           float64
	Time0, Time1     float64
	Material
}

func (this *MovingSphere) center(time float64) Point3 {
	scale := (time - this.Time0) / (this.Time1 - this.Time0)
	dir := GetDirection(this.Center0, this.Center1)
	return this.Center0.Move(dir.Mul(scale))
}

func (this *MovingSphere) hit(ray Ray, tMin, tMax float64) (bool, HitRecord) {
	c := this.center(ray.Time)
	sphere := Sphere{c, this.Radius, this.Material}
	return sphere.hit(ray, tMin, tMax)
}

func (this *MovingSphere) boundingBox(t0, t1 float64) (bool, Aabb) {
	center0 := this.center(t0)
	sphere0 := Sphere{center0, this.Radius, this.Material}
	_, aabb0 := sphere0.boundingBox(t0, t1)

	center1 := this.center(t1)
	sphere1 := Sphere{center1, this.Radius, this.Material}
	_, aabb1 := sphere1.boundingBox(t0, t1)
	return true, SurroundingBox(aabb0, aabb1)
}

func (this *MovingSphere) pdfValue(origin Point3, v Vec3) float64 {
	return 0.0
}

func (this *MovingSphere) random(origin Point3, rng *RandExt) Vec3 {
	return Vec3{X: 1, Y: 0, Z: 0}
}

type HittableList struct {
	Objects []Hittable
}

func MakeHittableList(objects ...Hittable) *HittableList {
	return &HittableList{objects}
}

func (this *HittableList) hit(ray Ray, tMin, tMax float64) (bool, HitRecord) {
	found := false
	var closest HitRecord
	for _, object := range this.Objects {
		hit, rec := object.hit(ray, tMin, tMax)
		if hit {
			found = true
			closest = rec
			tMax = rec.t
		}
	}
	return found, closest
}

func (this *HittableList) boundingBox(t0, t1 float64) (bool, Aabb) {
	found := false
	var surrounding Aabb
	for _, obj := range this.Objects {
		ok, aabb := obj.boundingBox(t0, t1)
		if ok {
			if !found {
				surrounding = aabb
				found = true
			} else {
				surrounding = SurroundingBox(surrounding, aabb)
			}
		}
	}
	return found, surrounding
}

func (this *HittableList) pdfValue(origin Point3, v Vec3) float64 {
	weight := float64(1) / float64(len(this.Objects))
	sum := float64(0)
	for _, obj := range this.Objects {
		sum += weight * obj.pdfValue(origin, v)
	}
	return sum
}

func (this *HittableList) random(origin Point3, rng *RandExt) Vec3 {
	idx := rng.IntN(len(this.Objects))
	return this.Objects[idx].random(origin, rng)
}

func GetRayColor(r Ray, bgColor Vec3, world Hittable, lights Hittable, maxDepth int, clamp RadianceClamp, rng *RandExt) Vec3 {
	// cameFromSpecular=true, bsdfPdf=0 for the primary ray: no prior NEE sample to weight against
	return clamp.apply(getRayColor(r, bgColor, world, lights, 0, maxDepth, true, false, 0, 0, rng, nil))
}

// GetAlbedo returns the unlit surface color at the ray's first hit, or bgColor
// if it hits nothing. It takes no random samples and follows no bounces, so
// it's a quick, noise-free way to check geometry, uvs and textures.
func GetAlbedo(r Ray, bgColor Vec3, world Hittable) Vec3 {
	hit, rec := world.hit(r, 0.001, 10000)
	if !hit {
		return bgColor
	}
	switch m := rec.Material.(type) {
	case *Lambertian:
		return m.albedo.GetValue(rec.u, rec.v, rec.p)
	case *Metal:
		return m.albedo
	case *Glossy:
		return m.albedo
	case *DiffuseLight:
		return m.emit.GetValue(rec.u, rec.v, rec.p)
	default:
		// no surface color of its own (e.g. Dielectric)
		return Vec3{X: 1.0, Y: 1.0, Z: 1.0}
	}
}

// BounceInfo is a diagnostic snapshot of one bounce along a traced path, for
// use with GetRayColorTraced to inspect a single pixel's path by hand.
type BounceInfo struct {
	Depth        int
	Hit          bool // false if the ray left the scene or hit maxDepth before any intersection
	Distance     float64
	HitPoint     Point3
	MaterialType string
	Attenuation  Vec3    // srec.attenuation as it will multiply the recursive (indirect) term
	EmittedRaw   Vec3    // Le at this hit, before MIS weighting
	EmitWeight   float64 // MIS weight applied to EmittedRaw; -1 if not applicable (specular bounce, primary ray, or no lights)
	Emitted      Vec3    // Le after weighting; what's actually added at this vertex
	Direct       Vec3    // NEE contribution sampled at this vertex
	Pdf          float64 // srec.pdf (bsdf pdf of the sampled direction); -1 for specular bounces
	RRProb       float64 // -1 if Russian roulette wasn't evaluated this bounce
	Note         string  // why the path continued or stopped here
}

// GetRayColorTraced behaves like GetRayColor but also returns a per-bounce
// trace of the path, for inspecting a specific pixel's samples by hand.
func GetRayColorTraced(r Ray, bgColor Vec3, world Hittable, lights Hittable, maxDepth int, clamp RadianceClamp, rng *RandExt) (Vec3, []BounceInfo) {
	trace := make([]BounceInfo, 0, maxDepth)
	direct, indirect := getRayColor(r, bgColor, world, lights, 0, maxDepth, true, false, 0, 0, rng, &trace)
	return clamp.apply(direct, indirect), trace
}

// getRayColor returns the radiance arriving along r, split for ClampIndirect.
// directLight has scattered off at most one non-specular surface on its way to
// the camera; indirectLight is everything else. pastDiffuse says whether the
// path already has such a surface behind it. In that case only this hit's own
// emission is still direct: it's the BSDF-sampled half of the previous
// vertex's direct lighting, whose light-sampled half is counted there.
func getRayColor(r Ray, bgColor Vec3, world Hittable, lights Hittable, depth int, maxDepth int, cameFromSpecular, pastDiffuse bool, bsdfPdf, lightPdf float64, rng *RandExt, trace *[]BounceInfo) (directLight, indirectLight Vec3) {
	if depth >= maxDepth {
		if trace != nil {
			*trace = append(*trace, BounceInfo{Depth: depth, EmitWeight: -1, Pdf: -1, RRProb: -1, Note: "max depth reached"})
		}
		return noColor, noColor
	}
	hit, rec := world.hit(r, 0.001, 10000)
	if !hit {
		if trace != nil {
			*trace = append(*trace, BounceInfo{Depth: depth, EmitWeight: -1, Pdf: -1, RRProb: -1, Note: "left the scene (background)"})
		}
		if cameFromSpecular || lights == nil {
			return bgColor, noColor
		}
		// symmetric to the emissive-surface case below: this bounce may also
		// have been reachable by NEE sampling the sky from the previous
		// vertex, so weight by power heuristic to avoid double-counting it.
		weight := powerHeuristic(bsdfPdf, lightPdf)
		return bgColor.Mul(weight), noColor
	}

	emittedRaw := noColor
	emitWeight := -1.0
	emitted := noColor
	if rec.frontFace {
		emittedRaw = rec.Material.Emitted(rec.u, rec.v, rec.p)
		if !emittedRaw.NearZero() {
			if cameFromSpecular || lights == nil {
				emitted = emittedRaw
			} else {
				// this light may also have been reachable by NEE from the
				// previous vertex; weight by power heuristic so we don't
				// double-count it.
				emitWeight = powerHeuristic(bsdfPdf, lightPdf)
				emitted = emittedRaw.Mul(emitWeight)
			}
		}
	}

	scattered, srec := rec.Material.Scatter(r, rec, rng)
	if !scattered {
		if trace != nil {
			*trace = append(*trace, BounceInfo{
				Depth: depth, Hit: true, Distance: rec.t, HitPoint: rec.p,
				MaterialType: fmt.Sprintf("%T", rec.Material), EmittedRaw: emittedRaw, EmitWeight: emitWeight, Emitted: emitted,
				Pdf: -1, RRProb: -1, Note: "no scatter (absorbed or emissive)",
			})
		}
		return emitted, noColor
	}

	direct := noColor
	if !srec.isSpecular && lights != nil {
		direct = sampleDirectLight(r, rec, world, lights, bgColor, rng)
	}

	rrProb := -1.0
	p := 1.0
	if depth >= rrStartBounce {
		// survival probability is based on this bounce's attenuation
		// (bounded [0,1] for physically sane materials).
		p = Clamp(srec.attenuation.MaxComponent(), rrMinProb, 1.0)
		rrProb = p
		if rng.Float64() > p {
			if trace != nil {
				*trace = append(*trace, BounceInfo{
					Depth: depth, Hit: true, Distance: rec.t, HitPoint: rec.p,
					MaterialType: fmt.Sprintf("%T", rec.Material), Attenuation: srec.attenuation,
					EmittedRaw: emittedRaw, EmitWeight: emitWeight, Emitted: emitted, Direct: direct,
					Pdf: -1, RRProb: rrProb, Note: "killed by Russian roulette",
				})
			}
			if pastDiffuse {
				return emitted, direct
			}
			return emitted.Add(direct), noColor
		}
	}

	bsdfPdfNext := -1.0
	lightPdfNext := -1.0
	if !srec.isSpecular {
		bsdfPdfNext = srec.pdf
		lightPdfNext = directLightPdf(lights, rec.p, rec.n, srec.specular.Direction)
	}

	if trace != nil {
		*trace = append(*trace, BounceInfo{
			Depth: depth, Hit: true, Distance: rec.t, HitPoint: rec.p,
			MaterialType: fmt.Sprintf("%T", rec.Material), Attenuation: srec.attenuation,
			EmittedRaw: emittedRaw, EmitWeight: emitWeight, Emitted: emitted, Direct: direct,
			Pdf: bsdfPdfNext, RRProb: rrProb, Note: "scattered",
		})
	}

	nextDirect, nextIndirect := getRayColor(srec.specular, bgColor, world, lights, depth+1, maxDepth, srec.isSpecular, pastDiffuse || !srec.isSpecular, bsdfPdfNext, lightPdfNext, rng, trace)
	throughput := srec.attenuation.Mul(1 / p)
	if pastDiffuse {
		return emitted, direct.Add(nextDirect.Add(nextIndirect).MulVec(throughput))
	}
	return emitted.Add(direct).Add(nextDirect.MulVec(throughput)), nextIndirect.MulVec(throughput)
}

// sampleDirectLight performs explicit next-event estimation: sample a point
// on the light, shadow-test it against the whole scene, and if visible,
// return its contribution weighted against the BSDF-sampling technique
// (power heuristic) to combine correctly with the indirect bounce. A shadow
// ray that escapes the scene entirely (no hit) is treated as reaching an
// unoccluded sky (see SkyLight): its radiance is bgColor rather than a
// surface's emission.
func sampleDirectLight(r Ray, rec HitRecord, world Hittable, lights Hittable, bgColor Vec3, rng *RandExt) Vec3 {
	lightDir, lightPdfVal := sampleDirectLightDirection(lights, rec.p, rec.n, rng)
	// MakeRayFromDirection normalizes; pdfValue must see that same normalized
	// direction (lights.random returns a vector whose magnitude is the
	// distance to the sampled point, not a unit vector, which would silently
	// scale pdfValue's cosine term by that distance otherwise).
	shadowRay := MakeRayFromDirection(rec.p, lightDir, r.Time)
	if lightPdfVal <= 0 {
		return noColor
	}
	bsdfPdfVal := rec.Material.ScatteringPDF(r, rec, shadowRay)
	if bsdfPdfVal <= 0 {
		return noColor
	}
	hit, lrec := world.hit(shadowRay, 0.001, 10000)
	var le Vec3
	if !hit {
		le = bgColor
	} else if !lrec.frontFace {
		return noColor // occluded, or grazing away from the sampled surface
	} else {
		le = lrec.Material.Emitted(lrec.u, lrec.v, lrec.p)
		if le.NearZero() {
			return noColor // shadow ray hit something, but it wasn't emissive
		}
	}
	bsdfCosine := rec.Material.BSDFCosine(r, rec, shadowRay)
	weight := powerHeuristic(lightPdfVal, bsdfPdfVal)
	return bsdfCosine.MulVec(le).Mul(weight / lightPdfVal)
}

// sampleDirectLightDirection obtains a direct-light sample and its matching
// PDF. Geometric lights use the original Hittable API; directional lights
// such as SkyLight can condition their distribution on the surface normal.
func sampleDirectLightDirection(lights Hittable, origin Point3, normal Vec3, rng *RandExt) (Vec3, float64) {
	if light, ok := lights.(DirectLight); ok {
		return light.sampleDirect(origin, normal, rng)
	}
	wi := lights.random(origin, rng)
	unitWi := wi.Normalize()
	return wi, lights.pdfValue(origin, unitWi)
}

// directLightPdf returns the PDF with which the direct-light technique at a
// vertex would have sampled wi. It is carried to the next vertex for MIS:
// at that point the previous surface normal is no longer available.
func directLightPdf(lights Hittable, origin Point3, normal Vec3, wi Vec3) float64 {
	if lights == nil {
		return 0
	}
	if light, ok := lights.(DirectLight); ok {
		return light.pdfDirect(origin, normal, wi)
	}
	return lights.pdfValue(origin, wi)
}

type RectXY struct {
	x0, y0 float64
	x1, y1 float64
	k      float64
	Material
}

func MakeRectXY(x0, y0, x1, y1, k float64, m Material) *RectXY {
	return &RectXY{x0, y0, x1, y1, k, m}
}

func (this *RectXY) boundingBox(t0, t1 float64) (bool, Aabb) {
	a := MakePoint3(this.x0, this.y0, this.k-0.0001)
	b := MakePoint3(this.x1, this.y1, this.k+0.0001)
	return true, Aabb{Min: a, Max: b}
}

func (this *RectXY) hit(ray Ray, tMin, tMax float64) (bool, HitRecord) {
	t := (this.k - ray.Origin.Z) * ray.InvDirection.Z
	if t < tMin || t > tMax {
		return false, noHit
	}
	x := ray.Origin.X + t*ray.Direction.X
	y := ray.Origin.Y + t*ray.Direction.Y
	if x < this.x0 || x > this.x1 || y < this.y0 || y > this.y1 {
		return false, noHit
	}
	hitPoint := ray.At(t)
	u := (x - this.x0) / (this.x1 - this.x0)
	v := (y - this.y0) / (this.y1 - this.y0)
	normal := Vec3{X: 0, Y: 0, Z: 1}
	return true, MakeHitRecord(ray, t, hitPoint, normal, this.Material, u, v)
}

func (this *RectXY) pdfValue(origin Point3, v Vec3) float64 {
	hit, rec := this.hit(MakeRayFromDirection(origin, v, 0), 0.001, 10000)
	if !hit {
		return 0.0
	}
	area := (this.x1 - this.x0) * (this.y1 - this.y0)
	distance2 := rec.t * rec.t
	cosine := Abs(Dot(v, rec.n))
	return distance2 / (cosine * area)
}

func (this *RectXY) random(origin Point3, rng *RandExt) Vec3 {
	randomPoint := MakePoint3(rng.Between(this.x0, this.x1), rng.Between(this.y0, this.y1), this.k)
	return GetDirection(origin, randomPoint)
}

type RectXZ struct {
	x0, z0 float64
	x1, z1 float64
	k      float64
	Material
}

func MakeRectXZ(x0, z0, x1, z1, k float64, m Material) *RectXZ {
	return &RectXZ{x0, z0, x1, z1, k, m}
}

func (this *RectXZ) boundingBox(t0, t1 float64) (bool, Aabb) {
	a := MakePoint3(this.x0, this.k-0.0001, this.z0)
	b := MakePoint3(this.x1, this.k+0.0001, this.z1)
	return true, Aabb{Min: a, Max: b}
}

func (this *RectXZ) hit(ray Ray, tMin, tMax float64) (bool, HitRecord) {
	t := (this.k - ray.Origin.Y) * ray.InvDirection.Y
	if t < tMin || t > tMax {
		return false, noHit
	}
	x := ray.Origin.X + t*ray.Direction.X
	z := ray.Origin.Z + t*ray.Direction.Z
	if x < this.x0 || x > this.x1 || z < this.z0 || z > this.z1 {
		return false, noHit
	}
	hitPoint := ray.At(t)
	u := (x - this.x0) / (this.x1 - this.x0)
	v := (z - this.z0) / (this.z1 - this.z0)
	normal := Vec3{X: 0, Y: 1, Z: 0}
	return true, MakeHitRecord(ray, t, hitPoint, normal, this.Material, u, v)
}

func (this *RectXZ) pdfValue(origin Point3, v Vec3) float64 {
	hit, rec := this.hit(MakeRayFromDirection(origin, v, 0), 0.001, 10000)
	if !hit {
		return 0.0
	}
	area := (this.x1 - this.x0) * (this.z1 - this.z0)
	distance2 := rec.t * rec.t
	cosine := Abs(Dot(v, rec.n))
	return distance2 / (cosine * area)
}

func (this *RectXZ) random(origin Point3, rng *RandExt) Vec3 {
	randomPoint := MakePoint3(rng.Between(this.x0, this.x1), this.k, rng.Between(this.z0, this.z1))
	return GetDirection(origin, randomPoint)
}

type RectYZ struct {
	y0, z0 float64
	y1, z1 float64
	k      float64
	Material
}

func MakeRectYZ(y0, z0, y1, z1, k float64, m Material) *RectYZ {
	return &RectYZ{y0, z0, y1, z1, k, m}
}

func (this *RectYZ) boundingBox(t0, t1 float64) (bool, Aabb) {
	a := MakePoint3(this.k-0.0001, this.y0, this.z0)
	b := MakePoint3(this.k+0.0001, this.y1, this.z1)
	return true, Aabb{Min: a, Max: b}
}

func (this *RectYZ) hit(ray Ray, tMin, tMax float64) (bool, HitRecord) {
	t := (this.k - ray.Origin.X) * ray.InvDirection.X
	if t < tMin || t > tMax {
		return false, noHit
	}
	y := ray.Origin.Y + t*ray.Direction.Y
	z := ray.Origin.Z + t*ray.Direction.Z
	if y < this.y0 || y > this.y1 || z < this.z0 || z > this.z1 {
		return false, noHit
	}
	hitPoint := ray.At(t)
	u := (y - this.y0) / (this.y1 - this.y0)
	v := (z - this.z0) / (this.z1 - this.z0)
	normal := Vec3{X: 1, Y: 0, Z: 0}
	return true, MakeHitRecord(ray, t, hitPoint, normal, this.Material, u, v)
}

func (this *RectYZ) pdfValue(origin Point3, v Vec3) float64 {
	hit, rec := this.hit(MakeRayFromDirection(origin, v, 0), 0.001, 10000)
	if !hit {
		return 0.0
	}
	area := (this.y1 - this.y0) * (this.z1 - this.z0)
	distance2 := rec.t * rec.t
	cosine := Abs(Dot(v, rec.n))
	return distance2 / (cosine * area)
}

func (this *RectYZ) random(origin Point3, rng *RandExt) Vec3 {
	randomPoint := MakePoint3(this.k, rng.Between(this.y0, this.y1), rng.Between(this.z0, this.z1))
	return GetDirection(origin, randomPoint)
}

type Box struct {
	min, max Point3
	sides    HittableList
	hittableNoPdf
}

func (this *Box) hit(r Ray, tMin, tMax float64) (bool, HitRecord) {
	return this.sides.hit(r, tMin, tMax)
}

func (this *Box) boundingBox(t0, t1 float64) (bool, Aabb) {
	return true, Aabb{Min: this.min, Max: this.max}
}

func MakeBox(p0, p1 Point3, m Material) *Box {
	sides := HittableList{
		[]Hittable{
			MakeRectXY(p0.X, p0.Y, p1.X, p1.Y, p1.Z, m),
			MakeRectXY(p0.X, p0.Y, p1.X, p1.Y, p0.Z, m),
			MakeRectXZ(p0.X, p0.Z, p1.X, p1.Z, p1.Y, m),
			MakeRectXZ(p0.X, p0.Z, p1.X, p1.Z, p0.Y, m),
			MakeRectYZ(p0.Y, p0.Z, p1.Y, p1.Z, p1.X, m),
			MakeRectYZ(p0.Y, p0.Z, p1.Y, p1.Z, p0.X, m),
		},
	}
	return &Box{p0, p1, sides, hittableNoPdf{}}
}

type Translate struct {
	obj    Hittable
	offset Vec3
}

func (this *Translate) hit(r Ray, tMin, tMax float64) (bool, HitRecord) {
	ray := MakeRayFromDirection(r.Origin.Move(this.offset.Mul(-1)), r.Direction, r.Time)
	hit, rec := this.obj.hit(ray, tMin, tMax)
	if !hit {
		return false, noHit
	}
	rec.p = rec.p.Move(this.offset)
	return true, rec
}

func (this *Translate) boundingBox(t0, t1 float64) (bool, Aabb) {
	ok, box := this.obj.boundingBox(t0, t1)
	if !ok {
		return false, box
	}
	return true, Aabb{
		Min: box.Min.Move(this.offset),
		Max: box.Max.Move(this.offset),
	}
}

func MakeTranslate(obj Hittable, displacement Vec3) *Translate {
	return &Translate{obj, displacement}
}

func (this *Translate) pdfValue(origin Point3, v Vec3) float64 {
	return this.obj.pdfValue(origin.Move(this.offset.Mul(-1)), v)
}

func (this *Translate) random(origin Point3, rng *RandExt) Vec3 {
	return this.obj.random(origin.Move(this.offset.Mul(-1)), rng)
}

type RotateY struct {
	obj                Hittable
	sinTheta, cosTheta float64
	hasBox             bool
	bbox               Aabb
	hittableNoPdf
}

func MakeRotateY(obj Hittable, angle float64) *RotateY {
	radians := DegreesToRadians(angle)
	sinTheta := math.Sin(radians)
	cosTheta := math.Cos(radians)
	hasBox, box := obj.boundingBox(0, 1)
	aabbBuilder := MakeAabbBuilder()
	for i := 0; i < 2; i++ {
		for j := 0; j < 2; j++ {
			for k := 0; k < 2; k++ {
				x := float64(i)*box.Max.X + (1-float64(i))*box.Min.X
				y := float64(j)*box.Max.Y + (1-float64(j))*box.Min.Y
				z := float64(k)*box.Max.Z + (1-float64(k))*box.Min.Z
				nx := cosTheta*x + sinTheta*z
				nz := -sinTheta*x + cosTheta*z
				p := MakePoint3(nx, y, nz)
				aabbBuilder.AddPoint(p)
			}
		}
	}
	bbox := aabbBuilder.GetBox()
	return &RotateY{obj, sinTheta, cosTheta, hasBox, bbox, hittableNoPdf{}}
}

func (this *RotateY) boundingBox(t0, t1 float64) (bool, Aabb) {
	return this.hasBox, this.bbox
}

func (this *RotateY) hit(r Ray, tMin, tMax float64) (bool, HitRecord) {
	origin := MakePoint3(
		this.cosTheta*r.Origin.X-this.sinTheta*r.Origin.Z,
		r.Origin.Y,
		this.sinTheta*r.Origin.X+this.cosTheta*r.Origin.Z,
	)
	direction := Vec3{
		X: this.cosTheta*r.Direction.X - this.sinTheta*r.Direction.Z,
		Y: r.Direction.Y,
		Z: this.sinTheta*r.Direction.X + this.cosTheta*r.Direction.Z,
	}

	rotated := MakeRayFromDirection(origin, direction, r.Time)
	hit, rec := this.obj.hit(rotated, tMin, tMax)
	if !hit {
		return false, noHit
	}

	p := MakePoint3(
		this.cosTheta*rec.p.X+this.sinTheta*rec.p.Z,
		rec.p.Y,
		-this.sinTheta*rec.p.X+this.cosTheta*rec.p.Z,
	)
	normal := Vec3{
		X: this.cosTheta*rec.n.X + this.sinTheta*rec.n.Z,
		Y: rec.n.Y,
		Z: -this.sinTheta*rec.n.X + this.cosTheta*rec.n.Z,
	}
	rec.p = p
	rec.n = normal
	return true, rec
}

type FlipFace struct {
	obj Hittable
	hittableNoPdf
}

func (this *FlipFace) boundingBox(t0, t1 float64) (bool, Aabb) {
	return this.obj.boundingBox(t0, t1)
}

func (this *FlipFace) hit(r Ray, tMin, tMax float64) (bool, HitRecord) {
	hit, rec := this.obj.hit(r, tMin, tMax)
	if !hit {
		return false, noHit
	}
	rec.frontFace = !rec.frontFace
	return hit, rec
}

func MakeFlipFace(obj Hittable) *FlipFace {
	return &FlipFace{obj, hittableNoPdf{}}
}

var (
	_ Hittable = (*Sphere)(nil)
	_ Hittable = (*MovingSphere)(nil)
	_ Hittable = (*HittableList)(nil)
	_ Hittable = (*RectXY)(nil)
	_ Hittable = (*RectXZ)(nil)
	_ Hittable = (*RectYZ)(nil)
	_ Hittable = (*Box)(nil)
	_ Hittable = (*Translate)(nil)
	_ Hittable = (*RotateY)(nil)
	_ Hittable = (*FlipFace)(nil)
)
