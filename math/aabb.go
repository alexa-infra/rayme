package math

import "math"

type Aabb struct {
	Min, Max Point3
}

func (self *Aabb) Hit(ray Ray, tMin, tMax float64) bool {
	// tMax < tMin (strict) rejects only a genuinely empty overlap; a
	// degenerate, zero-thickness slab (e.g. an axis-aligned triangle's
	// bounding box) makes tMax == tMin for the ray's single crossing point,
	// which must still count as a hit, not be rejected.

	// Here optimize division (min-origin)/direction by caching 1/direction in the ray.
	x1 := (self.Min.X - ray.Origin.X) * ray.InvDirection.X
	x2 := (self.Max.X - ray.Origin.X) * ray.InvDirection.X
	xMin := Min(x1, x2)
	xMax := Max(x1, x2)
	tMin = Max(xMin, tMin)
	tMax = Min(xMax, tMax)
	if tMax < tMin {
		return false
	}
	y1 := (self.Min.Y - ray.Origin.Y) * ray.InvDirection.Y
	y2 := (self.Max.Y - ray.Origin.Y) * ray.InvDirection.Y
	yMin := Min(y1, y2)
	yMax := Max(y1, y2)
	tMin = Max(yMin, tMin)
	tMax = Min(yMax, tMax)
	if tMax < tMin {
		return false
	}
	z1 := (self.Min.Z - ray.Origin.Z) * ray.InvDirection.Z
	z2 := (self.Max.Z - ray.Origin.Z) * ray.InvDirection.Z
	zMin := Min(z1, z2)
	zMax := Max(z1, z2)
	tMin = Max(zMin, tMin)
	tMax = Min(zMax, tMax)
	if tMax < tMin {
		return false
	}
	return true
}

// SurfaceArea is the proxy SAH uses for "probability a random ray crossing
// the parent box also crosses this one" (Cauchy's formula: for uniformly
// distributed directions that probability is proportional to surface area).
func (self *Aabb) SurfaceArea() float64 {
	dx := self.Max.X - self.Min.X
	dy := self.Max.Y - self.Min.Y
	dz := self.Max.Z - self.Min.Z
	return 2 * (dx*dy + dy*dz + dz*dx)
}

func SurroundingBox(box0, box1 *Aabb) *Aabb {
	small := MakePoint3(Min(box0.Min.X, box1.Min.X), Min(box0.Min.Y, box1.Min.Y), Min(box0.Min.Z, box1.Min.Z))
	big := MakePoint3(Max(box0.Max.X, box1.Max.X), Max(box0.Max.Y, box1.Max.Y), Max(box0.Max.Z, box1.Max.Z))
	return &Aabb{small, big}
}

type AabbBuilder struct {
	min, max Point3
	n        int
}

func MakeAabbBuilder() *AabbBuilder {
	inf := math.Inf(1)
	ninf := math.Inf(-1)
	min := MakePoint3(inf, inf, inf)
	max := MakePoint3(ninf, ninf, ninf)
	return &AabbBuilder{min, max, 0}
}

func (this *AabbBuilder) AddPoint(p Point3) {
	this.min.X = Min(this.min.X, p.X)
	this.max.X = Max(this.max.X, p.X)
	this.min.Y = Min(this.min.Y, p.Y)
	this.max.Y = Max(this.max.Y, p.Y)
	this.min.Z = Min(this.min.Z, p.Z)
	this.max.Z = Max(this.max.Z, p.Z)
	this.n++
}

func (this *AabbBuilder) GetBox() *Aabb {
	if this.n == 0 {
		p := MakePoint3(0, 0, 0)
		return &Aabb{p, p}
	}
	return &Aabb{this.min, this.max}
}
