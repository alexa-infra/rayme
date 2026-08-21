package render

import (
	"bufio"
	"fmt"
	. "github.com/alexa-infra/rayme/math"
	"os"
	"strconv"
	"strings"
)

// defaultObjMaterial is used for faces preceding the first usemtl directive,
// or referring to a material name absent from the materials map.
// var defaultObjMaterial Material = MakeLambertianSolidColor(MakeVec3(0.73, 0.73, 0.73))
var defaultObjMaterial Material = MakeLambertianSolidColor(MakeVec3(1.0, 0.0, 0.0))

// LoadObj reads a Wavefront .obj file at path and returns a HittableList
// with one mesh per usemtl segment, each assigned the corresponding entry
// from materials (looked up by name, falling back to defaultObjMaterial if
// missing). mtllib is ignored for now. Vertex normals (vn), if present, are
// used for smooth (Phong-interpolated) shading; faces without them fall back
// to MeshBuilder's flat per-face normal. Texture coordinates (vt), if
// present, are used for texture lookups; faces without them fall back to
// (0,0). Faces are triangulated by fanning out from their first vertex.
func LoadObj(path string, materials map[string]Material, rng *RandExt) (Hittable, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	builder := MakeMeshBuilder()
	numPositions := 0
	numNormals := 0
	numUvs := 0
	meshes := []Triangle{}
	currentMaterial := defaultObjMaterial

	flush := func() {
		if builder.HasFaces() {
			meshes = append(meshes, builder.GetTriangles(currentMaterial, rng)...)
			builder.ResetFaces()
		}
	}

	// resolveIndex turns a raw obj index (1-based, or negative meaning
	// relative to the current end of the list) into a 0-based index.
	resolveIndex := func(raw, count int) (int, error) {
		if raw > 0 {
			return raw - 1, nil
		}
		if raw < 0 {
			idx := count + raw
			if idx >= 0 {
				return idx, nil
			}
		}
		return 0, fmt.Errorf("index %d out of range", raw)
	}

	scanner := bufio.NewScanner(file)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)

		switch fields[0] {
		case "v":
			if len(fields) < 4 {
				return nil, fmt.Errorf("%s:%d: malformed vertex line %q", path, lineNum, line)
			}
			x, errX := strconv.ParseFloat(fields[1], 64)
			y, errY := strconv.ParseFloat(fields[2], 64)
			z, errZ := strconv.ParseFloat(fields[3], 64)
			if errX != nil || errY != nil || errZ != nil {
				return nil, fmt.Errorf("%s:%d: malformed vertex line %q", path, lineNum, line)
			}
			builder.AddPosition(MakePoint3(x, y, z))
			numPositions++
		case "vn":
			if len(fields) < 4 {
				return nil, fmt.Errorf("%s:%d: malformed normal line %q", path, lineNum, line)
			}
			x, errX := strconv.ParseFloat(fields[1], 64)
			y, errY := strconv.ParseFloat(fields[2], 64)
			z, errZ := strconv.ParseFloat(fields[3], 64)
			if errX != nil || errY != nil || errZ != nil {
				return nil, fmt.Errorf("%s:%d: malformed normal line %q", path, lineNum, line)
			}
			builder.AddNormal(MakeVec3(x, y, z).Normalize())
			numNormals++
		case "vt":
			if len(fields) < 3 {
				return nil, fmt.Errorf("%s:%d: malformed texcoord line %q", path, lineNum, line)
			}
			u, errU := strconv.ParseFloat(fields[1], 64)
			v, errV := strconv.ParseFloat(fields[2], 64)
			if errU != nil || errV != nil {
				return nil, fmt.Errorf("%s:%d: malformed texcoord line %q", path, lineNum, line)
			}
			builder.AddTexCoord(MakeVec2(u, v))
			numUvs++
		case "f":
			if len(fields) < 4 {
				return nil, fmt.Errorf("%s:%d: face has fewer than 3 vertices %q", path, lineNum, line)
			}
			builder.BeginPolygon()
			for _, ref := range fields[1:] {
				parts := strings.Split(ref, "/")
				rawPos, err := strconv.Atoi(parts[0])
				if err != nil {
					return nil, fmt.Errorf("%s:%d: malformed face vertex %q", path, lineNum, ref)
				}
				pos, err := resolveIndex(rawPos, numPositions)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: face vertex %q: %v", path, lineNum, ref, err)
				}
				uv := -1
				if len(parts) >= 2 && parts[1] != "" {
					rawUv, err := strconv.Atoi(parts[1])
					if err != nil {
						return nil, fmt.Errorf("%s:%d: malformed face texcoord %q", path, lineNum, ref)
					}
					uv, err = resolveIndex(rawUv, numUvs)
					if err != nil {
						return nil, fmt.Errorf("%s:%d: face vertex %q: %v", path, lineNum, ref, err)
					}
				}
				normal := -1
				if len(parts) == 3 && parts[2] != "" {
					rawNormal, err := strconv.Atoi(parts[2])
					if err != nil {
						return nil, fmt.Errorf("%s:%d: malformed face normal %q", path, lineNum, ref)
					}
					normal, err = resolveIndex(rawNormal, numNormals)
					if err != nil {
						return nil, fmt.Errorf("%s:%d: face vertex %q: %v", path, lineNum, ref, err)
					}
				}
				builder.AddVertex(pos, normal, uv)
			}
			builder.EndPolygon()
		case "usemtl":
			if len(fields) < 2 {
				return nil, fmt.Errorf("%s:%d: malformed usemtl line %q", path, lineNum, line)
			}
			flush()
			name := fields[1]
			mat, ok := materials[name]
			if !ok {
				mat = defaultObjMaterial
			}
			currentMaterial = mat
		default:
			// g, o, s, mtllib, and anything else: ignored.
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	flush()

	return MakeBvhTriangle(meshes, 0, 1, rng), nil
}
