package render

import (
	. "github.com/alexa-infra/rayme/math"
	"math"
)

type Camera struct {
	lensRadius      float64
	focusDist       float64
	viewportHeight  float64
	viewportWidth   float64
	t1, t2          float64
	origin          *Point3
	horizontal      *Vec3
	vertical        *Vec3
	lowerLeftCorner *Point3
	onb             *Onb
}

func MakeCamera(vfov, aspectRatio, aperture, focusDist float64, t1, t2 float64) *Camera {
	theta := DegreesToRadians(vfov)
	h := math.Tan(theta / 2.0)
	viewportHeight := 2.0 * h
	viewportWidth := aspectRatio * viewportHeight
	lensRadius := aperture / 2.0
	return &Camera{lensRadius, focusDist, viewportHeight, viewportWidth, t1, t2, nil, nil, nil, nil, nil}
}

func (c *Camera) LookAt(point, origin *Point3, up *Vec3) {
	dir := GetDirection(point, origin) // note, negative
	onb := MakeOnbFromDirection(dir, up)
	horizontal := onb.U.Mul(c.viewportWidth * c.focusDist)
	vertical := onb.V.Mul(c.viewportHeight * c.focusDist)
	forward := onb.W.Mul(-c.focusDist)
	c.lowerLeftCorner = origin.Move(horizontal.Mul(-0.5)).Move(vertical.Mul(-0.5)).Move(forward)
	c.onb = onb
	c.horizontal = horizontal
	c.vertical = vertical
	c.origin = origin
}

func (c *Camera) getTargetCoord(s, t float64) *Point3 {
	return c.lowerLeftCorner.Move(c.horizontal.Mul(s)).Move(c.vertical.Mul(t))
}

func (c *Camera) CastRay(s, t float64, rng *RandExt) *Ray {
	var origin *Point3 = c.origin
	if c.lensRadius != 0.0 {
		rd := rng.RandomInUnitDisk().Mul(c.lensRadius)
		offset := c.onb.Local(rd)
		origin = origin.Move(offset)
	}
	target := c.getTargetCoord(s, t)
	return MakeRayFromPoints(origin, target, rng.Between(c.t1, c.t2))
}
