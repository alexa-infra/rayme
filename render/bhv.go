package render

import (
	. "github.com/alexa-infra/rayme/math"
	"sort"
)

type Bvh struct {
	// children holds left at [0], right at [1]. hit indexes into this pair
	// rather than branching on left/right by name, so the near/far traversal
	// order below is a single array lookup instead of duplicated code.
	children [2]Hittable
	box      *Aabb
	axis     int
	hittableNoPdf
}

func (this *Bvh) hit(ray Ray, tMin, tMax float64) (bool, *HitRecord) {
	if !this.box.Hit(ray, tMin, tMax) {
		return false, nil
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

func (this *Bvh) boundingBox(t0, t1 float64) (bool, *Aabb) {
	return true, this.box
}

func MakeBvh(objects []Hittable, t0, t1 float64, rng *RandExt) *Bvh {
	if len(objects) == 0 {
		return nil
	}
	if len(objects) == 1 {
		first := objects[0]
		_, box := first.boundingBox(t0, t1)
		return &Bvh{[2]Hittable{first, first}, box, 0, hittableNoPdf{}}
	}
	axis := rng.Intn(3)
	if axis == 0 {
		sort.Slice(objects, func(i, j int) bool {
			_, box1 := objects[i].boundingBox(t0, t1)
			_, box2 := objects[j].boundingBox(t0, t1)
			return box1.Min.X < box2.Min.X
		})
	} else if axis == 1 {
		sort.Slice(objects, func(i, j int) bool {
			_, box1 := objects[i].boundingBox(t0, t1)
			_, box2 := objects[j].boundingBox(t0, t1)
			return box1.Min.Y < box2.Min.Y
		})
	} else {
		sort.Slice(objects, func(i, j int) bool {
			_, box1 := objects[i].boundingBox(t0, t1)
			_, box2 := objects[j].boundingBox(t0, t1)
			return box1.Min.Z < box2.Min.Z
		})
	}
	mid := len(objects) / 2
	left := MakeBvh(objects[:mid], t0, t1, rng)
	right := MakeBvh(objects[mid:], t0, t1, rng)
	_, box1 := left.boundingBox(t0, t1)
	_, box2 := right.boundingBox(t0, t1)
	box := SurroundingBox(box1, box2)
	return &Bvh{[2]Hittable{left, right}, box, axis, hittableNoPdf{}}
}

func MakeBvhFromList(list *HittableList, t0, t1 float64, r *RandExt) *Bvh {
	return MakeBvh(list.Objects, t0, t1, r)
}
