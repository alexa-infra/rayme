package render

import (
	"math"
	"testing"

	. "github.com/alexa-infra/rayme/math"
)

func TestTransformedHitFaces(t *testing.T) {
	mat := MakeDielectric(1.5)
	sphere := &Sphere{Center: MakePoint3(1, 0, 0), Radius: 1, Material: mat}
	cases := []struct {
		name            string
		object          Hittable
		outside, inside Point3
		direction       Vec3
	}{
		{"translated", MakeTranslate(sphere, MakeVec3(3, 0, 0)), MakePoint3(1, 0, 0), MakePoint3(4, 0, 0), MakeVec3(1, 0, 0)},
		{"rotated", MakeRotateY(sphere, 90), MakePoint3(0, 0, 2), MakePoint3(0, 0, -1), MakeVec3(0, 0, -1)},
		{"combined", MakeTranslate(MakeRotateY(sphere, 90), MakeVec3(3, 0, 0)), MakePoint3(3, 0, 2), MakePoint3(3, 0, -1), MakeVec3(0, 0, -1)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, rayCase := range []struct {
				name   string
				origin Point3
				front  bool
			}{{"enter", tc.outside, true}, {"exit", tc.inside, false}} {
				t.Run(rayCase.name, func(t *testing.T) {
					ray := MakeRayFromDirection(rayCase.origin, tc.direction, 0)
					hit, rec := tc.object.hit(ray, 0.001, 100)
					if !hit {
						t.Fatal("expected hit")
					}
					if rec.frontFace != rayCase.front {
						t.Errorf("frontFace = %v, want %v", rec.frontFace, rayCase.front)
					}
					if Dot(rec.n, ray.Direction) > -0.999999 {
						t.Errorf("normal %v does not oppose ray %v", rec.n, ray.Direction)
					}
					if GetDirection(ray.At(rec.t), rec.p).Length() > 1e-9 {
						t.Errorf("hit point %v does not match ray at t=%v", rec.p, rec.t)
					}
				})
			}
		})
	}
}

func TestTranslatedLightSampling(t *testing.T) {
	light := MakeRectXY(-1, -1, 1, 1, 0, MakeDiffuseLightFromColor(MakeVec3(1, 1, 1)))
	offset := MakeVec3(3, 2, 4)
	translated := MakeTranslate(light, offset)
	origin := MakePoint3(3, 2, 8)
	localOrigin := origin.Move(offset.Mul(-1))
	rng1, rng2 := MakeRandExt(42), MakeRandExt(42)
	for i := 0; i < 100; i++ {
		direction := translated.random(origin, rng1)
		expected := light.random(localOrigin, rng2)
		if direction.Sub(expected).Length() > 1e-9 {
			t.Fatalf("sample %v, want %v", direction, expected)
		}
		ray := MakeRayFromDirection(origin, direction, 0)
		if hit, _ := translated.hit(ray, 0.001, 100); !hit {
			t.Fatalf("sampled direction %v misses translated light", direction)
		}
		got := translated.pdfValue(origin, ray.Direction)
		want := light.pdfValue(localOrigin, ray.Direction)
		if got <= 0 || math.Abs(got-want) > 1e-9 {
			t.Fatalf("pdf = %v, want %v", got, want)
		}
	}
}
