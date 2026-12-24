package render

import (
	"testing"

	. "github.com/alexa-infra/rayme/math"
)

func TestGetAlbedo(t *testing.T) {
	bg := MakeVec3(0.1, 0.2, 0.3)
	color := MakeVec3(0.8, 0.4, 0.2)
	white := MakeVec3(1, 1, 1)
	toward := MakeRayFromDirection(MakePoint3(0, 0, 5), MakeVec3(0, 0, -1), 0)
	away := MakeRayFromDirection(MakePoint3(0, 0, 5), MakeVec3(0, 0, 1), 0)

	tests := []struct {
		name     string
		ray      Ray
		material Material
		want     Vec3
	}{
		{"miss", away, MakeLambertianSolidColor(color), bg},
		{"lambertian", toward, MakeLambertianSolidColor(color), color},
		{"metal", toward, MakeMetal(color, 0.1), color},
		{"glossy", toward, MakeGlossy(color, 0.5), color},
		{"light", toward, MakeDiffuseLightFromColor(color), color},
		{"dielectric", toward, MakeDielectric(1.5), white},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			world := &Sphere{Center: MakePoint3(0, 0, 0), Radius: 1, Material: tt.material}
			if got := GetAlbedo(tt.ray, bg, world); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}
