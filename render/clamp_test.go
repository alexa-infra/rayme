package render

import (
	"math"
	"testing"

	. "github.com/alexa-infra/rayme/math"
)

func TestRadianceClampApply(t *testing.T) {
	direct := MakeVec3(8, 4, 0)
	indirect := MakeVec3(0, 6, 12)
	tests := []struct {
		name  string
		clamp RadianceClamp
		want  Vec3
	}{
		{"none", RadianceClamp{Mode: ClampNone, Max: 3}, MakeVec3(8, 10, 12)},
		{"indirect", RadianceClamp{Mode: ClampIndirect, Max: 3}, MakeVec3(8, 5.5, 3)},
		{"all", RadianceClamp{Mode: ClampAll, Max: 3}, MakeVec3(2, 2.5, 3)},
		{"below limit", RadianceClamp{Mode: ClampAll, Max: 20}, MakeVec3(8, 10, 12)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.clamp.apply(direct, indirect); got.Sub(tt.want).Length() > 1e-12 {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

// A light surrounding everything makes each path's radiance predictable, so
// these check which paths count as direct and which as indirect.
func TestGetRayColorSplitsDirectAndIndirect(t *testing.T) {
	const le = 10.0
	sky := MakeVec3(le, le, le)
	ray := MakeRayFromDirection(MakePoint3(0, 0, 5), MakeVec3(0, 0, -1), 0)
	mirror := MakeMetal(MakeVec3(0.5, 0.5, 0.5), 0)
	diffuse := MakeLambertianSolidColor(MakeVec3(0.5, 0.5, 0.5))
	ball := &Sphere{Center: MakePoint3(0, 0, 0), Radius: 1, Material: diffuse}

	tests := []struct {
		name             string
		world            Hittable
		pastDiffuse      bool
		direct, indirect float64
	}{
		{"light seen directly", &HittableList{}, false, le, 0},
		{"light seen in a mirror", &Sphere{Center: MakePoint3(0, 0, 0), Radius: 1, Material: mirror}, false, le / 2, 0},
		{"one diffuse bounce", ball, false, le / 2, 0},
		{"light hit after a diffuse bounce", &HittableList{}, true, le, 0},
		{"second diffuse bounce", ball, true, 0, le / 2},
		{"caustic", &Sphere{Center: MakePoint3(0, 0, 0), Radius: 1, Material: mirror}, true, 0, le / 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			direct, indirect := getRayColor(ray, sky, tt.world, nil, 0, 50, true, tt.pastDiffuse, 0, 0, MakeRandExt(1), nil)
			if math.Abs(direct.X-tt.direct) > 1e-9 || math.Abs(indirect.X-tt.indirect) > 1e-9 {
				t.Errorf("got direct %g, indirect %g; want %g, %g", direct.X, indirect.X, tt.direct, tt.indirect)
			}
		})
	}
}
