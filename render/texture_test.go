package render

import "testing"

func TestImageTexturePixelAtRepeats(t *testing.T) {
	tex := &ImageTexture{Width: 4, Height: 8}

	tests := []struct {
		name string
		u, v float64
		x, y int
	}{
		{"inside", 0.375, 0.3125, 1, 5},
		{"above range", 2.375, 3.3125, 1, 5},
		{"below range", -1.625, -0.6875, 1, 5},
		{"lower corner", 0.0, 0.0, 0, 7},
		{"upper corner stays on last pixel", 1.0, 1.0, 3, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			x, y := tex.pixelAt(tt.u, tt.v)
			if x != tt.x || y != tt.y {
				t.Errorf("pixelAt(%v, %v) = (%d, %d), want (%d, %d)", tt.u, tt.v, x, y, tt.x, tt.y)
			}
		})
	}
}
