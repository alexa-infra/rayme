package math

type Vec2 struct {
	X, Y float64
}

func MakeVec2(x, y float64) Vec2 {
	return Vec2{x, y}
}

func (v Vec2) Mul(t float64) Vec2 {
	return Vec2{X: v.X * t, Y: v.Y * t}
}

func (v Vec2) Add(a Vec2) Vec2 {
	return Vec2{X: v.X + a.X, Y: v.Y + a.Y}
}
