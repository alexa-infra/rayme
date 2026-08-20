package math

import (
	"math"
	rand "math/rand/v2"
)

type RandExt struct {
	*rand.Rand
}

func MakeRandExt(seed int) *RandExt {
	randGen := rand.New(rand.NewPCG(uint64(seed), 0))
	return &RandExt{randGen}
}

func (this *RandExt) Between(a, b float64) float64 {
	return this.Rand.Float64()*(b-a) + a
}

func (this *RandExt) RandomInUnitSphere() Vec3 {
	theta := this.Between(0, 2*math.Pi)
	phi := this.Between(0, math.Pi)
	r := this.Between(0, 1)
	sinTheta := math.Sin(theta)
	cosTheta := math.Cos(theta)
	sinPhi := math.Sin(phi)
	cosPhi := math.Cos(phi)
	x := r * sinPhi * cosTheta
	y := r * sinPhi * sinTheta
	z := r * cosPhi
	return Vec3{x, y, z}
}

func (this *RandExt) RandomInHemisphere(normal Vec3) Vec3 {
	v := this.RandomInUnitSphere()
	if Dot(v, normal) > 0 {
		return v
	}
	return v.Mul(-1.0)
}

// StratifiedSquare returns n jittered samples covering [0,1)x[0,1). Samples
// are stratified into a ceil(sqrt(n)) x ceil(sqrt(n)) grid of cells (one
// jittered point per cell) and the cell order is shuffled, so consumers that
// only take a prefix of the result still get a spread-out subset rather than
// a corner of the grid. This reduces sample clumping compared to drawing n
// points uniformly at random, which is prone to leaving gaps and forming
// clusters.
func (this *RandExt) StratifiedSquare(n int) []Vec3 {
	if n <= 0 {
		return nil
	}
	grid := int(math.Ceil(math.Sqrt(float64(n))))
	cell := 1.0 / float64(grid)
	type cellIdx struct{ i, j int }
	cells := make([]cellIdx, 0, grid*grid)
	for i := 0; i < grid; i++ {
		for j := 0; j < grid; j++ {
			cells = append(cells, cellIdx{i, j})
		}
	}
	this.Rand.Shuffle(len(cells), func(a, b int) {
		cells[a], cells[b] = cells[b], cells[a]
	})
	samples := make([]Vec3, n)
	for k := 0; k < n; k++ {
		c := cells[k%len(cells)]
		x := (float64(c.i) + this.Rand.Float64()) * cell
		y := (float64(c.j) + this.Rand.Float64()) * cell
		samples[k] = Vec3{x, y, 0.0}
	}
	return samples
}

func (this *RandExt) RandomInUnitDisk() Vec3 {
	angle := this.Between(0, 2*math.Pi)
	r := this.Between(0, 1)
	x := r * math.Cos(angle)
	y := r * math.Sin(angle)
	return Vec3{x, y, 0.0}
}

// RandomUnitVector returns a direction sampled uniformly over the unit
// sphere (uniform solid angle), via Archimedes' hat-box theorem: z uniform
// in [-1,1] and azimuth uniform in [0,2*pi) already gives uniform surface
// area, with no separate weighting by sin(phi) needed.
func (this *RandExt) RandomUnitVector() Vec3 {
	z := this.Between(-1, 1)
	phi := this.Between(0, 2*math.Pi)
	r := math.Sqrt(1 - z*z)
	x := r * math.Cos(phi)
	y := r * math.Sin(phi)
	return Vec3{x, y, z}
}

func (this *RandExt) RandomCosineDirection() Vec3 {
	r1 := this.Between(0, 1)
	r2 := this.Between(0, 1)
	z := math.Sqrt(1 - r2)
	phi := 2 * math.Pi * r1
	x := math.Cos(phi) * math.Sqrt(r2)
	y := math.Sin(phi) * math.Sqrt(r2)
	return Vec3{x, y, z}
}

func (this *RandExt) RandomToSphere(radius, distance2 float64) Vec3 {
	r1 := this.Between(0, 1)
	r2 := this.Between(0, 1)
	z := 1 + r2*(math.Sqrt(1-radius*radius/distance2)-1)
	phi := 2 * math.Pi * r1
	x := math.Cos(phi) * math.Sqrt(1-z*z)
	y := math.Sin(phi) * math.Sqrt(1-z*z)
	return Vec3{x, y, z}
}
