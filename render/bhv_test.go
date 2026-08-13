package render

import (
	"math/rand"
	"testing"

	. "github.com/alexa-infra/rayme/math"
)

func TestBvhSahMatchesBruteForce(t *testing.T) {
	rng := MakeRandExt(42)
	mat := MakeLambertianSolidColor(MakeVec3(1, 1, 1))
	rnd := rand.New(rand.NewSource(7))

	var objs []Hittable
	for i := 0; i < 500; i++ {
		c := MakePoint3(rnd.Float64()*20-10, rnd.Float64()*20-10, rnd.Float64()*20-10)
		r := 0.05 + rnd.Float64()*0.4
		objs = append(objs, &Sphere{Center: c, Radius: r, Material: mat})
	}

	bvh := MakeBvh(objs, 0, 1, rng)
	list := MakeHittableList(objs...)

	// depth sanity: leaf sizes should be bounded
	var checkLeaf func(h Hittable)
	var maxLeaf int
	var countLeaves, countInternal int
	checkLeaf = func(h Hittable) {
		b, ok := h.(*Bvh)
		if !ok {
			return
		}
		if b.objects != nil {
			countLeaves++
			if len(b.objects) > maxLeaf {
				maxLeaf = len(b.objects)
			}
			return
		}
		countInternal++
		checkLeaf(b.children[0])
		checkLeaf(b.children[1])
	}
	checkLeaf(bvh)
	t.Logf("leaves=%d internal=%d maxLeafSize=%d", countLeaves, countInternal, maxLeaf)
	if maxLeaf > bvhMaxLeafObjects {
		t.Errorf("leaf exceeds bvhMaxLeafObjects: %d > %d", maxLeaf, bvhMaxLeafObjects)
	}

	for i := 0; i < 2000; i++ {
		origin := MakePoint3(rnd.Float64()*30-15, rnd.Float64()*30-15, rnd.Float64()*30-15)
		dir := MakeVec3(rnd.Float64()*2-1, rnd.Float64()*2-1, rnd.Float64()*2-1).Normalize()
		ray := MakeRayFromDirection(origin, dir, 0)

		hitB, recB := bvh.hit(ray, 0.001, 1e9)
		hitL, recL := list.hit(ray, 0.001, 1e9)

		if hitB != hitL {
			t.Fatalf("mismatch hit: bvh=%v list=%v origin=%v dir=%v", hitB, hitL, origin, dir)
		}
		if hitB && Abs(recB.t-recL.t) > 1e-9 {
			t.Fatalf("mismatch t: bvh=%v list=%v", recB.t, recL.t)
		}
	}
}
