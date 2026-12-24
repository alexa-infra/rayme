package render

import (
	"math"
	"testing"

	. "github.com/alexa-infra/rayme/math"
)

func TestSkyLightCosineHemisphereSampling(t *testing.T) {
	sky := MakeSkyLight()
	rng := MakeRandExt(7)
	origin := MakePoint3(1, 2, 3)
	normal := MakeVec3(0, 1, 0)

	for range 1000 {
		wi, pdf := sky.sampleDirect(origin, normal, rng)
		cosine := Dot(normal, wi)
		if cosine < 0 {
			t.Fatalf("sampled direction below hemisphere: dot=%v", cosine)
		}
		want := cosine / math.Pi
		if math.Abs(pdf-want) > 1e-12 {
			t.Fatalf("pdf=%v, want %v", pdf, want)
		}
	}

	if got := sky.pdfDirect(origin, normal, MakeVec3(0, -1, 0)); got != 0 {
		t.Fatalf("below-hemisphere pdf=%v, want 0", got)
	}
}
