package render

import (
	"math"
	"os"
	"testing"

	. "github.com/alexa-infra/rayme/math"
)

func TestLoadObjSmoothNormals(t *testing.T) {
	content := `v -1 0 0
v 1 0 0
v 0 1 0
vn -0.5 0.3 1
vn 0.5 0.3 1
vn 0 1 1
f 1//1 2//2 3//3
`
	tmp, err := os.CreateTemp("", "tri-*.obj")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmp.Name())
	tmp.WriteString(content)
	tmp.Close()

	rng := MakeRandExt(1)
	mat := MakeLambertianSolidColor(MakeVec3(1, 1, 1))
	mesh, err := LoadObj(tmp.Name(), mat, rng)
	if err != nil {
		t.Fatal(err)
	}

	bvh := mesh.(*Bvh)
	tri := bvh.left.(*Triangle)

	// hit near v0 (-1,0,0), shooting from the side the vertex normals face
	// (+z) so MakeHitRecord doesn't flip the normal: it should be close to vn1.
	r := MakeRayFromDirection(MakePoint3(-0.99, 0.005, 5), MakeVec3(0, 0, -1), 0)
	hit, rec := tri.hit(r, 0.001, 10000)
	if !hit {
		t.Fatal("expected hit near v0")
	}
	want := MakeVec3(-0.5, 0.3, 1).Normalize()
	if Distance(rec.n.AsPoint3(), want.AsPoint3()) > 0.05 {
		t.Errorf("normal near v0 = %v, want close to %v", rec.n, want)
	}

	// hit near centroid: normal should be close to average of the three (== vn3-ish, symmetric)
	r2 := MakeRayFromDirection(MakePoint3(0, 0.33, 5), MakeVec3(0, 0, -1), 0)
	hit2, rec2 := tri.hit(r2, 0.001, 10000)
	if !hit2 {
		t.Fatal("expected hit near centroid")
	}
	if math.Abs(rec2.n.X) > 0.05 {
		t.Errorf("normal near centroid X = %v, want close to 0 (symmetric)", rec2.n.X)
	}
}
