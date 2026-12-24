package math

import (
	"math"
	"testing"
)

func TestRandomInUnitSphereUniformVolume(t *testing.T) {
	const samples = 200000
	const bins = 4
	// Equal-volume radial shells, combined with equal-solid-angle angular bins.
	var counts [bins][bins][bins]int
	rng := MakeRandExt(12345)
	for i := 0; i < samples; i++ {
		p := rng.RandomInUnitSphere()
		radius := math.Sqrt(p.Length2())
		if radius >= 1 || math.IsNaN(radius) {
			t.Fatalf("sample outside unit sphere: %v", p)
		}
		if radius == 0 {
			continue
		}
		radial := int(radius * radius * radius * bins)
		polar := int((p.Z/radius + 1) * 0.5 * bins)
		azimuth := int((math.Atan2(p.Y, p.X) + math.Pi) / (2 * math.Pi) * bins)
		// Roundoff at the upper boundary must not create an invalid index.
		radial = min(radial, bins-1)
		polar = min(polar, bins-1)
		azimuth = min(azimuth, bins-1)
		counts[radial][polar][azimuth]++
	}
	expected := float64(samples) / (bins * bins * bins)
	// A fixed seed makes the test deterministic. This tolerance is over five
	// standard deviations per bin, while still catching substantial bias.
	tolerance := 0.10 * expected
	for r := range counts {
		for z := range counts[r] {
			for a, count := range counts[r][z] {
				if math.Abs(float64(count)-expected) > tolerance {
					t.Errorf("bin radius=%d polar=%d azimuth=%d: got %d, want %.0f ± %.0f", r, z, a, count, expected, tolerance)
				}
			}
		}
	}
}

func TestRandomInUnitDiskUniformArea(t *testing.T) {
	const samples = 200000
	const bins = 4
	// Equal-area annuli and equal-angle sectors each have the same area.
	var counts [bins][bins]int
	rng := MakeRandExt(67890)
	for i := 0; i < samples; i++ {
		p := rng.RandomInUnitDisk()
		radius2 := p.Length2()
		if radius2 >= 1 || math.IsNaN(radius2) || p.Z != 0 {
			t.Fatalf("sample outside unit disk: %v", p)
		}
		radial := min(int(radius2*bins), bins-1)
		angle := min(int((math.Atan2(p.Y, p.X)+math.Pi)/(2*math.Pi)*bins), bins-1)
		counts[radial][angle]++
	}
	expected := float64(samples) / (bins * bins)
	tolerance := 0.06 * expected
	for r := range counts {
		for a, count := range counts[r] {
			if math.Abs(float64(count)-expected) > tolerance {
				t.Errorf("bin radius=%d angle=%d: got %d, want %.0f ± %.0f", r, a, count, expected, tolerance)
			}
		}
	}
}
