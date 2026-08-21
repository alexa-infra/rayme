package render

import (
	. "github.com/alexa-infra/rayme/math"
)

type BvhTriangle struct {
	// objects holds a leaf's primitives, tested linearly; nil for an
	// internal node. children holds left at [0], right at [1] for an
	// internal node; zero value for a leaf.
	objects  []Triangle
	children [2]*BvhTriangle
	box      Aabb
	axis     int
	hittableNoPdf
}

var _ Hittable = (*BvhTriangle)(nil)

func (this *BvhTriangle) hit(ray Ray, tMin, tMax float64) (bool, HitRecord) {
	if !this.box.Hit(ray, tMin, tMax) {
		return false, noHit
	}
	if this.objects != nil {
		found := false
		var closest HitRecord
		for _, obj := range this.objects {
			hit, rec := obj.hit(ray, tMin, tMax)
			if hit {
				found = true
				closest = rec
				tMax = rec.t
			}
		}
		return found, closest
	}
	var dirAlongAxis float64
	switch this.axis {
	case 0:
		dirAlongAxis = ray.Direction.X
	case 1:
		dirAlongAxis = ray.Direction.Y
	default:
		dirAlongAxis = ray.Direction.Z
	}
	// Objects were sorted ascending along this.axis when this node was
	// built, so left's contents lie before right's along that axis: a ray
	// moving in the positive direction reaches left first, one moving
	// negative reaches right first.
	near, far := 0, 1
	if dirAlongAxis < 0 {
		near, far = 1, 0
	}
	hitNear, r1 := this.children[near].hit(ray, tMin, tMax)
	if hitNear {
		tMax = r1.t
	}
	hitFar, r2 := this.children[far].hit(ray, tMin, tMax)
	if hitFar {
		return true, r2
	}
	return hitNear, r1
}

func (this *BvhTriangle) boundingBox(t0, t1 float64) (bool, Aabb) {
	return true, this.box
}

func MakeBvhTriangle(triangles []Triangle, t0, t1 float64, _ *RandExt) *BvhTriangle {
	if len(triangles) == 0 {
		return nil
	}
	prims := make([]bvhPrim, len(triangles))
	for i, obj := range triangles {
		_, box := obj.boundingBox(t0, t1)
		centroid := MakePoint3(
			(box.Min.X+box.Max.X)*0.5,
			(box.Min.Y+box.Max.Y)*0.5,
			(box.Min.Z+box.Max.Z)*0.5,
		)
		prims[i] = bvhPrim{i, box, centroid}
	}
	return buildBvhTriNode(prims, triangles)
}

func MakeBvhTriangleFromList(list []*BvhTriangle, t0, t1 float64, rng *RandExt) *BvhTriangle {
	if len(list) == 1 {
		return list[0]
	}
	mid := len(list) / 2
	left := MakeBvhTriangleFromList(list[:mid], t0, t1, rng)
	right := MakeBvhTriangleFromList(list[mid:], t0, t1, rng)
	box := SurroundingBox(left.box, right.box)
	return &BvhTriangle{nil, [2]*BvhTriangle{left, right}, box, 0, hittableNoPdf{}}
}

func makeBvhTriLeaf(prims []bvhPrim, triangles []Triangle, box Aabb) *BvhTriangle {
	objects := make([]Triangle, len(prims))
	for i, p := range prims {
		objects[i] = triangles[p.id]
	}
	return &BvhTriangle{objects, [2]*BvhTriangle{}, box, 0, hittableNoPdf{}}
}

func buildBvhTriNode(prims []bvhPrim, triangles []Triangle) *BvhTriangle {
	nodeBox := prims[0].box
	centroidMin := prims[0].centroid
	centroidMax := prims[0].centroid
	for _, p := range prims[1:] {
		nodeBox = SurroundingBox(nodeBox, p.box)
		centroidMin = MakePoint3(
			min(centroidMin.X, p.centroid.X),
			min(centroidMin.Y, p.centroid.Y),
			min(centroidMin.Z, p.centroid.Z),
		)
		centroidMax = MakePoint3(
			max(centroidMax.X, p.centroid.X),
			max(centroidMax.Y, p.centroid.Y),
			max(centroidMax.Z, p.centroid.Z),
		)
	}

	if len(prims) == 1 {
		return makeBvhTriLeaf(prims, triangles, nodeBox)
	}

	axis, split, ok := chooseSahSplit(prims, nodeBox, centroidMin, centroidMax)
	if !ok {
		if len(prims) <= bvhMaxLeafObjects {
			return makeBvhTriLeaf(prims, triangles, nodeBox)
		}
		// Every axis has zero centroid extent (e.g. coincident bounding
		// boxes): SAH has no signal to split on, but the leaf still needs
		// to be bounded in size, so fall back to an arbitrary even split.
		mid := len(prims) / 2
		left := buildBvhTriNode(prims[:mid], triangles)
		right := buildBvhTriNode(prims[mid:], triangles)
		box := SurroundingBox(left.box, right.box)
		return &BvhTriangle{nil, [2]*BvhTriangle{left, right}, box, 0, hittableNoPdf{}}
	}

	mid := partitionPrims(prims, axis, centroidMin, centroidMax, split)
	left := buildBvhTriNode(prims[:mid], triangles)
	right := buildBvhTriNode(prims[mid:], triangles)
	box := SurroundingBox(left.box, right.box)
	return &BvhTriangle{nil, [2]*BvhTriangle{left, right}, box, axis, hittableNoPdf{}}
}
