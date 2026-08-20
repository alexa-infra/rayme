package render

import (
	. "github.com/alexa-infra/rayme/math"
	"math"
)

// SkyLight is an idealized, infinitely distant, uniform-radiance sky used as
// an explicit next-event-estimation light for scenes with no other area
// lights (e.g. an enclosed hall lit only by ambient sky bleeding in through
// openings). It has no physical surface: hit always misses, so it
// contributes nothing if ever unioned into world geometry. pdfValue is the
// constant density of sampling a direction uniformly over the full sphere,
// matching what random draws; getRayColor and sampleDirectLight treat an
// escaping/unoccluded ray toward it as seeing the background color.
type SkyLight struct{}

var _ Hittable = (*SkyLight)(nil)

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

const uniformSpherePdf = 1.0 / (4.0 * math.Pi)

func (this *SkyLight) pdfValue(origin Point3, v Vec3) float64 {
	return uniformSpherePdf
}

func (this *SkyLight) random(origin Point3, rng *RandExt) Vec3 {
	return rng.RandomUnitVector()
}
