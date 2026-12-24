package main

import (
	"math"
	"testing"
)

func TestPixelSampleCoordinate(t *testing.T) {
	for _, tc := range []struct {
		name   string
		pixel  int
		offset float64
		size   int
		want   float64
	}{
		{"first pixel left edge", 0, 0, 4, 0},
		{"first pixel center", 0, 0.5, 4, 0.125},
		{"adjacent pixel edge", 1, 0, 4, 0.25},
		{"last pixel center", 3, 0.5, 4, 0.875},
		{"last pixel near edge", 3, 0.999, 4, 0.99975},
		{"single pixel center", 0, 0.5, 1, 0.5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := pixelSampleCoordinate(tc.pixel, tc.offset, tc.size)
			if math.Abs(got-tc.want) > 1e-12 || math.IsNaN(got) || got < 0 || got >= 1 {
				t.Errorf("pixelSampleCoordinate(%d, %g, %d) = %g, want %g in [0,1)", tc.pixel, tc.offset, tc.size, got, tc.want)
			}
		})
	}
}
