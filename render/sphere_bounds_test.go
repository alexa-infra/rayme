package render

import (
	"testing"

	. "github.com/alexa-infra/rayme/math"
)

func TestSphereBoundingBox(t *testing.T) {
	for _, radius := range []float64{2, -2} {
		sphere := Sphere{Center: MakePoint3(3, -4, 5), Radius: radius}
		ok, box := sphere.boundingBox(0, 1)
		want := Aabb{Min: MakePoint3(1, -6, 3), Max: MakePoint3(5, -2, 7)}
		if !ok || box != want {
			t.Errorf("radius %g: bounding box = %v, %v; want %v, true", radius, box, ok, want)
		}
	}
}

func TestMovingSphereBoundingBox(t *testing.T) {
	sphere := MovingSphere{Center0: MakePoint3(0, 1, 2), Center1: MakePoint3(4, -3, 6), Radius: 2, Time0: 0, Time1: 1}
	ok, box := sphere.boundingBox(0.25, 0.75)
	want := Aabb{Min: MakePoint3(-1, -4, 1), Max: MakePoint3(5, 2, 7)}
	if !ok || box != want {
		t.Errorf("bounding box = %v, %v; want %v, true", box, ok, want)
	}
}
