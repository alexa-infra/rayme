package math

// Reinhard applies the simple Reinhard tone-mapping operator (Reinhard et
// al., 2002), compressing unbounded HDR radiance into [0,1) per channel:
// c / (1 + c).
func Reinhard(c Vec3) Vec3 {
	return Vec3{
		X: c.X / (1.0 + c.X),
		Y: c.Y / (1.0 + c.Y),
		Z: c.Z / (1.0 + c.Z),
	}
}

// ACESFilm applies Stephen Hill's fitted approximation of the ACES filmic
// tone-mapping curve, per channel, clamped to [0,1].
func ACESFilm(c Vec3) Vec3 {
	const a = 2.51
	const b = 0.03
	const cc = 2.43
	const d = 0.59
	const e = 0.14
	tonemap := func(x float64) float64 {
		return Clamp(x*(a*x+b)/(x*(cc*x+d)+e), 0.0, 1.0)
	}
	return Vec3{
		X: tonemap(c.X),
		Y: tonemap(c.Y),
		Z: tonemap(c.Z),
	}
}
