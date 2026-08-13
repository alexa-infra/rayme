package math

type Ray struct {
	Origin       Point3
	Direction    Vec3
	InvDirection Vec3
	Time         float64
}

func MakeRayFromPoints(origin, target Point3, time float64) Ray {
	dir := GetDirection(origin, target).Normalize()
	invDir := MakeVec3(1 / dir.X, 1 / dir.Y, 1 / dir.Z)
	return Ray{origin, dir, invDir, time}
}

func MakeRayFromDirection(origin Point3, dir Vec3, time float64) Ray {
	dir = dir.Normalize()
	invDir := MakeVec3(1 / dir.X, 1 / dir.Y, 1 / dir.Z)
	return Ray{origin, dir, invDir, time}
}

func (r Ray) At(t float64) Point3 {
	return r.Origin.Move(r.Direction.Mul(t))
}
