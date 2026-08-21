package render

import (
	. "github.com/alexa-infra/rayme/math"
	"math"
)

type MeshBuilder struct {
	indexArr     []int
	posArr       []Point3
	normalArr    []Vec3
	uvArr        []Vec2
	vertexPosArr []int
	vertexNrmArr []int
	vertexUvArr  []int
	lastIndex    int
	faceCount    int
	vertexCache  map[[3]int]int
}

type Triangle struct {
	v0, v1, v2    Point3
	n0, n1, n2    Vec3
	uv0, uv1, uv2 Vec2
	material      Material
	edge1, edge2  Vec3
	hasAlpha      bool
}

var _ Hittable = (*Triangle)(nil)

func MakeMeshBuilder() *MeshBuilder {
	return &MeshBuilder{
		indexArr:     []int{},
		posArr:       []Point3{},
		normalArr:    []Vec3{},
		uvArr:        []Vec2{},
		vertexPosArr: []int{},
		vertexNrmArr: []int{},
		vertexUvArr:  []int{},
		vertexCache:  map[[3]int]int{},
	}
}

func (this *MeshBuilder) AddPosition(p Point3) int {
	idx := len(this.posArr)
	this.posArr = append(this.posArr, p)
	return idx
}

func (this *MeshBuilder) AddNormal(n Vec3) int {
	idx := len(this.normalArr)
	this.normalArr = append(this.normalArr, n)
	return idx
}

// AddTexCoord appends a texture coordinate from a vt line.
func (this *MeshBuilder) AddTexCoord(uv Vec2) int {
	idx := len(this.uvArr)
	this.uvArr = append(this.uvArr, uv)
	return idx
}

func (this *MeshBuilder) BeginPolygon() {
	this.lastIndex = len(this.indexArr)
	this.indexArr = append(this.indexArr, 0)
}

// AddVertex appends a vertex to the current polygon, identified by a
// position index from AddPosition and, optionally, a normal index from
// AddNormal and a texcoord index from AddTexCoord. Pass normal/uv = -1 when
// the mesh has no per-vertex normal/texcoord for this vertex; GetTriMesh
// then falls back to the triangle's flat face normal, or (0,0), for it.
func (this *MeshBuilder) AddVertex(pos, normal, uv int) {
	key := [3]int{pos, normal, uv}
	idx, ok := this.vertexCache[key]
	if !ok {
		idx = len(this.vertexPosArr)
		this.vertexPosArr = append(this.vertexPosArr, pos)
		this.vertexNrmArr = append(this.vertexNrmArr, normal)
		this.vertexUvArr = append(this.vertexUvArr, uv)
		this.vertexCache[key] = idx
	}
	this.indexArr = append(this.indexArr, idx)
	this.indexArr[this.lastIndex] += 1
}

func (this *MeshBuilder) EndPolygon() {
	count := this.indexArr[this.lastIndex]
	if count <= 2 {
		this.indexArr = this.indexArr[:this.lastIndex]
	} else {
		this.faceCount++
	}
}

// HasFaces reports whether any polygon has been added since construction or
// the last ResetFaces call.
func (this *MeshBuilder) HasFaces() bool {
	return this.faceCount > 0
}

// ResetFaces discards the accumulated polygons (but keeps the shared
// position and normal arrays), so the builder can start accumulating a new
// mesh segment from the same vertex pool. Used by LoadObj to split a single
// .obj file into one mesh per usemtl segment.
func (this *MeshBuilder) ResetFaces() {
	this.indexArr = []int{}
	this.vertexPosArr = []int{}
	this.vertexNrmArr = []int{}
	this.vertexUvArr = []int{}
	this.vertexCache = map[[3]int]int{}
	this.lastIndex = 0
	this.faceCount = 0
}

func (this *MeshBuilder) GetTriangles(material Material, rng *RandExt) []Triangle {
	hasAlpha := material.HasAlpha()
	faces := []Triangle{}
	for i := 0; i < len(this.indexArr); i++ {
		count := this.indexArr[i]
		v0 := this.indexArr[i+1]
		v1 := this.indexArr[i+2]
		for j := 0; j < count-2; j++ {
			v2 := this.indexArr[i+3+j]
			p0 := this.posArr[this.vertexPosArr[v0]]
			p1 := this.posArr[this.vertexPosArr[v1]]
			p2 := this.posArr[this.vertexPosArr[v2]]
			a := GetDirection(p0, p1)
			b := GetDirection(p0, p2)
			faceNormal := Cross(b, a).Normalize()
			n0 := this.vertexNormal(v0, faceNormal)
			n1 := this.vertexNormal(v1, faceNormal)
			n2 := this.vertexNormal(v2, faceNormal)
			uv0 := this.vertexUv(v0)
			uv1 := this.vertexUv(v1)
			uv2 := this.vertexUv(v2)
			faces = append(faces, Triangle{p0, p1, p2, n0, n1, n2, uv0, uv1, uv2, material, a, b, hasAlpha})
			v1 = v2
		}
		i += count
	}
	return faces
}

// vertexNormal returns the mesh vertex's stored normal, or faceNormal if it
// has none (i.e. the source data had no per-vertex normal for it).
func (this *MeshBuilder) vertexNormal(vertex int, faceNormal Vec3) Vec3 {
	idx := this.vertexNrmArr[vertex]
	if idx < 0 {
		return faceNormal
	}
	return this.normalArr[idx]
}

// vertexUv returns the mesh vertex's stored texcoord, or (0,0) if it has
// none (i.e. the source data had no per-vertex texcoord for it).
func (this *MeshBuilder) vertexUv(vertex int) Vec2 {
	idx := this.vertexUvArr[vertex]
	if idx < 0 {
		return Vec2{}
	}
	return this.uvArr[idx]
}

func (this *Triangle) hit(r Ray, tMin, tMax float64) (bool, HitRecord) {
	//edge1 := GetDirection(this.v0, this.v1)
	//edge2 := GetDirection(this.v0, this.v2)
	h := Cross(r.Direction, this.edge2)
	det := Dot(this.edge1, h)
	if Abs(det) < 1e-8 {
		return false, noHit // in triangle plane
	}
	invDet := float64(1) / det
	s := GetDirection(this.v0, r.Origin)
	u := Dot(s, h) * invDet
	if u < 0 || u > 1 {
		return false, noHit
	}
	q := Cross(s, this.edge1)
	v := Dot(r.Direction, q) * invDet
	if v < 0 || u+v > 1 {
		return false, noHit
	}
	t := Dot(this.edge2, q) * invDet
	//if Abs(t) < 1e-8 {
	if t < tMin || t > tMax {
		return false, noHit
	}
	// u, v are the barycentric weights of v1, v2 (v0's weight is the
	// remainder); interpolating the per-vertex normals with them gives
	// smooth (Phong) shading when the source mesh supplied normals, and
	// reproduces the flat face normal when it didn't (n0 == n1 == n2).
	w := 1 - u - v
	uv := this.uv0.Mul(w).Add(this.uv1.Mul(u)).Add(this.uv2.Mul(v))
	if this.hasAlpha && this.material.GetAlpha(uv.X, uv.Y) < alphaCutoff {
		// Cutout region of the texture (e.g. transparent background around a
		// feather sprite): treat the triangle as if it weren't there, so the
		// ray keeps going and can hit whatever's behind it.
		return false, noHit
	}
	normal := this.n0.Mul(w).Add(this.n1.Mul(u)).Add(this.n2.Mul(v)).Normalize()
	return true, MakeHitRecord(r, t, r.At(t), normal, this.material, uv.X, uv.Y)
}

// alphaCutoff is the opacity threshold below which Triangle.hit discards the
// hit for cutout (alpha-tested) textures, rather than blending.
const alphaCutoff = uint8(128)

func (this *Triangle) boundingBox(t0, t1 float64) (bool, Aabb) {
	builder := MakeAabbBuilder()
	builder.AddPoint(this.v0)
	builder.AddPoint(this.v1)
	builder.AddPoint(this.v2)
	return true, builder.GetBox()
}

func (this *Triangle) pdfValue(origin Point3, v Vec3) float64 {
	return 0.0
}

func (this *Triangle) random(origin Point3, rng *RandExt) Vec3 {
	return Vec3{X: 1, Y: 0, Z: 0}
}

func MakeCubeMesh(material Material, rng *RandExt) Hittable {
	x := Vec3{X: 1, Y: 0, Z: 0}
	y := Vec3{X: 0, Y: 1, Z: 0}
	z := Vec3{X: 0, Y: 0, Z: 1}
	origin := MakePoint3(-0.5, -0.5, -0.5)
	meshBuilder := MakeMeshBuilder()
	meshBuilder.AddPosition(origin)
	meshBuilder.AddPosition(origin.Move(x))
	meshBuilder.AddPosition(origin.Move(x).Move(z))
	meshBuilder.AddPosition(origin.Move(z))
	meshBuilder.AddPosition(origin.Move(y))
	meshBuilder.AddPosition(origin.Move(y).Move(x))
	meshBuilder.AddPosition(origin.Move(y).Move(x).Move(z))
	meshBuilder.AddPosition(origin.Move(y).Move(z))
	addQuad := func(v0, v1, v2, v3 int) {
		meshBuilder.BeginPolygon()
		meshBuilder.AddVertex(v0, -1, -1)
		meshBuilder.AddVertex(v1, -1, -1)
		meshBuilder.AddVertex(v2, -1, -1)
		meshBuilder.AddVertex(v3, -1, -1)
		meshBuilder.EndPolygon()
	}
	addQuad(0, 1, 2, 3)
	addQuad(0, 1, 5, 4)
	addQuad(2, 3, 7, 6)
	addQuad(1, 2, 6, 5)
	addQuad(0, 4, 7, 3)
	addQuad(7, 6, 5, 4)
	return MakeBvhTriangle(meshBuilder.GetTriangles(material, rng), 0, 1, rng)
}

func MakeSphereMesh(material Material, radius float64, numSegments int, rng *RandExt) Hittable {
	meshBuilder := MakeMeshBuilder()
	for i := 1; i < numSegments-1; i++ {
		y := float64(1) - float64(2*i)/float64(numSegments-1)
		r := math.Sin(math.Acos(y)) * radius
		for j := 0; j < numSegments; j++ {
			p := (math.Pi * float64(2*j)) / float64(numSegments)
			x := r * math.Sin(p)
			z := r * math.Cos(p)
			v := MakePoint3(x, y*radius, z)
			meshBuilder.AddPosition(v)
		}
	}
	top := meshBuilder.AddPosition(MakePoint3(0, radius, 0))
	bottom := meshBuilder.AddPosition(MakePoint3(0, -radius, 0))

	for i := 1; i < numSegments-2; i++ {
		for j := 0; j < numSegments-1; j++ {
			nextRow := i*numSegments + j
			prevRow := nextRow - numSegments
			meshBuilder.BeginPolygon()
			meshBuilder.AddVertex(prevRow, -1, -1)
			meshBuilder.AddVertex(nextRow, -1, -1)
			meshBuilder.AddVertex(nextRow+1, -1, -1)
			meshBuilder.AddVertex(prevRow+1, -1, -1)
			meshBuilder.EndPolygon()
		}
		nextLast := i*numSegments + (numSegments - 1)
		nextFirst := i * numSegments
		prevLast := nextLast - numSegments
		prevFirst := nextFirst - numSegments
		meshBuilder.BeginPolygon()
		meshBuilder.AddVertex(prevLast, -1, -1)
		meshBuilder.AddVertex(nextLast, -1, -1)
		meshBuilder.AddVertex(nextFirst, -1, -1)
		meshBuilder.AddVertex(prevFirst, -1, -1)
		meshBuilder.EndPolygon()
	}
	for i := 0; i < numSegments-1; i++ {
		meshBuilder.BeginPolygon()
		meshBuilder.AddVertex(i, -1, -1)
		meshBuilder.AddVertex(i+1, -1, -1)
		meshBuilder.AddVertex(top, -1, -1)
		meshBuilder.EndPolygon()
	}
	meshBuilder.BeginPolygon()
	meshBuilder.AddVertex(numSegments-1, -1, -1)
	meshBuilder.AddVertex(0, -1, -1)
	meshBuilder.AddVertex(top, -1, -1)
	meshBuilder.EndPolygon()

	lastRow := (numSegments - 3) * numSegments
	for i := 0; i < numSegments-1; i++ {
		meshBuilder.BeginPolygon()
		meshBuilder.AddVertex(lastRow+i, -1, -1)
		meshBuilder.AddVertex(lastRow+i+1, -1, -1)
		meshBuilder.AddVertex(bottom, -1, -1)
		meshBuilder.EndPolygon()
	}
	meshBuilder.BeginPolygon()
	meshBuilder.AddVertex(lastRow+(numSegments-1), -1, -1)
	meshBuilder.AddVertex(lastRow, -1, -1)
	meshBuilder.AddVertex(bottom, -1, -1)
	meshBuilder.EndPolygon()

	return MakeBvhTriangle(meshBuilder.GetTriangles(material, rng), 0, 1, rng)
}
