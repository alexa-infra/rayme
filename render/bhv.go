package render

import (
	. "github.com/alexa-infra/rayme/math"
)

const (
	bvhNumBuckets = 32
	// Relative units, only their ratio matters. Primitives here (spheres,
	// triangles) are cheap to intersect, so cost one traversal step the same
	// as one intersection test.
	bvhTraversalCost  = 1.0
	bvhIntersectCost  = 1.0
	bvhMaxLeafObjects = 4
)

type Bvh struct {
	// objects holds a leaf's primitives, tested linearly; nil for an
	// internal node. children holds left at [0], right at [1] for an
	// internal node; zero value for a leaf.
	objects  []Hittable
	children [2]*Bvh
	box      Aabb
	axis     int
	hittableNoPdf
}

var _ Hittable = (*Bvh)(nil)

func (this *Bvh) hit(ray Ray, tMin, tMax float64) (bool, HitRecord) {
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

func (this *Bvh) boundingBox(t0, t1 float64) (bool, Aabb) {
	return true, this.box
}

// bvhPrim caches a primitive's box and centroid for the duration of the
// build so SAH binning doesn't recompute boundingBox() repeatedly.
type bvhPrim struct {
	id       int
	box      Aabb
	centroid Point3
}

func centroidComponent(p Point3, axis int) float64 {
	switch axis {
	case 0:
		return p.X
	case 1:
		return p.Y
	default:
		return p.Z
	}
}

func MakeBvh(objects []Hittable, t0, t1 float64, _ *RandExt) *Bvh {
	if len(objects) == 0 {
		return nil
	}
	prims := make([]bvhPrim, len(objects))
	for i, obj := range objects {
		_, box := obj.boundingBox(t0, t1)
		centroid := MakePoint3(
			(box.Min.X+box.Max.X)*0.5,
			(box.Min.Y+box.Max.Y)*0.5,
			(box.Min.Z+box.Max.Z)*0.5,
		)
		prims[i] = bvhPrim{i, box, centroid}
	}
	return buildBvhNode(prims, objects)
}

func MakeBvhFromList(list *HittableList, t0, t1 float64, r *RandExt) *Bvh {
	return MakeBvh(list.Objects, t0, t1, r)
}

func makeBvhLeaf(prims []bvhPrim, objects []Hittable, box Aabb) *Bvh {
	ret := make([]Hittable, len(prims))
	for i, p := range prims {
		ret[i] = objects[p.id]
	}
	return &Bvh{ret, [2]*Bvh{}, box, 0, hittableNoPdf{}}
}

func buildBvhNode(prims []bvhPrim, objects []Hittable) *Bvh {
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
		return makeBvhLeaf(prims, objects, nodeBox)
	}

	axis, split, ok := chooseSahSplit(prims, nodeBox, centroidMin, centroidMax)
	if !ok {
		if len(prims) <= bvhMaxLeafObjects {
			return makeBvhLeaf(prims, objects, nodeBox)
		}
		// Every axis has zero centroid extent (e.g. coincident bounding
		// boxes): SAH has no signal to split on, but the leaf still needs
		// to be bounded in size, so fall back to an arbitrary even split.
		mid := len(prims) / 2
		left := buildBvhNode(prims[:mid], objects)
		right := buildBvhNode(prims[mid:], objects)
		box := SurroundingBox(left.box, right.box)
		return &Bvh{nil, [2]*Bvh{left, right}, box, 0, hittableNoPdf{}}
	}

	mid := partitionPrims(prims, axis, centroidMin, centroidMax, split)
	left := buildBvhNode(prims[:mid], objects)
	right := buildBvhNode(prims[mid:], objects)
	box := SurroundingBox(left.box, right.box)
	return &Bvh{nil, [2]*Bvh{left, right}, box, axis, hittableNoPdf{}}
}

type bvhBucket struct {
	count int
	box   Aabb
	found bool
}

// chooseSahSplit bins each axis into bvhNumBuckets buckets by centroid,
// then evaluates the SAH cost of splitting at each bucket boundary using
// the surrounding-box surface area of everything to either side (Cauchy's
// formula: crossing probability is proportional to surface area). It
// returns the cheapest (axis, bucket) split found, or ok=false if making
// this node a leaf is cheaper than any split.
func chooseSahSplit(prims []bvhPrim, nodeBox Aabb, centroidMin, centroidMax Point3) (bestAxis, bestSplit int, ok bool) {
	nodeSA := nodeBox.SurfaceArea()
	leafCost := bvhIntersectCost * float64(len(prims))
	bestAxis = -1
	bestCost := 0.0

	for axis := 0; axis < 3; axis++ {
		cMin := centroidComponent(centroidMin, axis)
		cMax := centroidComponent(centroidMax, axis)
		extent := cMax - cMin
		if extent <= 0 {
			continue
		}

		var buckets [bvhNumBuckets]bvhBucket
		for _, p := range prims {
			b := int(bvhNumBuckets * (centroidComponent(p.centroid, axis) - cMin) / extent)
			if b >= bvhNumBuckets {
				b = bvhNumBuckets - 1
			}
			buckets[b].count++
			if !buckets[b].found {
				buckets[b].found = true
				buckets[b].box = p.box
			} else {
				buckets[b].box = SurroundingBox(buckets[b].box, p.box)
			}
		}

		numSplits := bvhNumBuckets - 1
		leftBox := make([]Aabb, numSplits)
		leftCount := make([]int, numSplits)
		rightBox := make([]Aabb, numSplits)
		rightCount := make([]int, numSplits)

		var box Aabb
		found := false
		count := 0
		for i := 0; i < numSplits; i++ {
			if buckets[i].count > 0 {
				count += buckets[i].count
				if !found {
					found = true
					box = buckets[i].box
				} else {
					box = SurroundingBox(box, buckets[i].box)
				}
			}
			leftBox[i] = box
			leftCount[i] = count
		}

		found = false
		count = 0
		for i := bvhNumBuckets - 1; i >= 1; i-- {
			if buckets[i].count > 0 {
				count += buckets[i].count
				if !found {
					found = true
					box = buckets[i].box
				} else {
					box = SurroundingBox(box, buckets[i].box)
				}
			}
			rightBox[i-1] = box
			rightCount[i-1] = count
		}

		for i := 0; i < numSplits; i++ {
			if leftCount[i] == 0 || rightCount[i] == 0 {
				continue
			}
			cost := bvhTraversalCost + bvhIntersectCost*
				(leftBox[i].SurfaceArea()*float64(leftCount[i])+rightBox[i].SurfaceArea()*float64(rightCount[i]))/nodeSA
			if bestAxis < 0 || cost < bestCost {
				bestCost = cost
				bestAxis = axis
				bestSplit = i
			}
		}
	}

	if bestAxis < 0 {
		return 0, 0, false
	}
	if len(prims) <= bvhMaxLeafObjects && bestCost >= leafCost {
		return 0, 0, false
	}
	return bestAxis, bestSplit, true
}

// partitionPrims reorders prims in place so every primitive whose bucket
// (by the same binning chooseSahSplit used) is <= splitBucket comes first,
// and returns the boundary index. Since chooseSahSplit only ever returns a
// split where both sides of that exact bucket boundary are non-empty, the
// returned index is guaranteed to be strictly between 0 and len(prims).
func partitionPrims(prims []bvhPrim, axis int, centroidMin, centroidMax Point3, splitBucket int) int {
	cMin := centroidComponent(centroidMin, axis)
	cMax := centroidComponent(centroidMax, axis)
	extent := cMax - cMin
	bucketOf := func(p bvhPrim) int {
		b := int(bvhNumBuckets * (centroidComponent(p.centroid, axis) - cMin) / extent)
		if b >= bvhNumBuckets {
			b = bvhNumBuckets - 1
		}
		return b
	}
	i, j := 0, len(prims)-1
	for i <= j {
		for i <= j && bucketOf(prims[i]) <= splitBucket {
			i++
		}
		for i <= j && bucketOf(prims[j]) > splitBucket {
			j--
		}
		if i < j {
			prims[i], prims[j] = prims[j], prims[i]
			i++
			j--
		}
	}
	return i
}
