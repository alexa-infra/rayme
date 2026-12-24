package render

import (
	. "github.com/alexa-infra/rayme/math"
	"math"
)

// SkyLight is an idealized, infinitely distant, uniform-radiance sky used as
// an explicit next-event-estimation light for scenes with no other area
// lights (e.g. an enclosed hall lit only by ambient sky bleeding in through
// openings). It has no physical surface: hit always misses, so it
// contributes nothing if ever unioned into world geometry. Direct sampling
// uses the cosine-weighted hemisphere about the shading normal, avoiding
// shadow rays that cannot contribute under a surface BSDF.
type SkyLight struct{}

var _ Hittable = (*SkyLight)(nil)
var _ DirectLight = (*SkyLight)(nil)

func MakeSkyLight() *SkyLight {
	return &SkyLight{}
}

var noHit HitRecord
var noAabb Aabb

func (this *SkyLight) hit(r Ray, tMin, tMax float64) (bool, HitRecord) {
	return false, noHit
}

func (this *SkyLight) boundingBox(t0, t1 float64) (bool, Aabb) {
	return false, noAabb
}

// pdfValue/random provide the legacy uniform-sphere fallback when SkyLight
// is wrapped in a HittableList. Direct rendering selects DirectLight instead,
// using the normal-dependent cosine distribution below.
const uniformSpherePdf = 1.0 / (4.0 * math.Pi)

func (this *SkyLight) pdfValue(origin Point3, v Vec3) float64 {
	return uniformSpherePdf
}

func (this *SkyLight) random(origin Point3, rng *RandExt) Vec3 {
	return rng.RandomUnitVector()
}

func (this *SkyLight) sampleDirect(origin Point3, normal Vec3, rng *RandExt) (Vec3, float64) {
	onb := BuildOnbFromW(normal)
	wi := onb.Local(rng.RandomCosineDirection())
	return wi, this.pdfDirect(origin, normal, wi)
}

func (this *SkyLight) pdfDirect(origin Point3, normal Vec3, wi Vec3) float64 {
	cosine := Dot(normal, wi)
	if cosine <= 0 {
		return 0
	}
	return cosine / math.Pi
}
