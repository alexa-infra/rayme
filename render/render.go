package render

import (
	. "github.com/alexa-infra/rayme/math"
	"image"
	"math"
	"sync"
)

type Pixel struct {
	x, y int
}

func Render(camera *Camera, samplesPerPixel int, seed int, imageWidth, imageHeight int, maxDepth int, world, lights Hittable, bgColor *Vec3) *image.RGBA64 {
	rng := MakeRandExt(seed)

	samples := []*Vec3{&Vec3{0.0, 0.0, 0.0}}
	for i := 0; i < samplesPerPixel; i++ {
		samples = append(samples, rng.RandomInUnitDisk())
	}

	in := make(chan Pixel)
	var wg sync.WaitGroup
	scale := 1.0 / float64(len(samples))
	zero := Vec3{0, 0, 0}
	myImg := image.NewRGBA64(image.Rect(0, 0, imageWidth, imageHeight))

	renderRay := func(u, v float64, r *RandExt) *Vec3 {
		ray := camera.CastRay(u, v, r)
		rayColor := GetRayColor(ray, bgColor, world, lights, maxDepth, r)
		return rayColor
	}
	renderPixel := func(p Pixel, r *RandExt) {
		sumColor := &zero
		for _, s := range samples {
			u := (float64(p.x) + s.X) / float64(imageWidth-1)
			v := (float64(p.y) + s.Y) / float64(imageHeight-1)
			rayColor := renderRay(u, v, r)
			sumColor = sumColor.Add(rayColor)
		}
		sumColor = &Vec3{
			math.Sqrt(sumColor.X * scale),
			math.Sqrt(sumColor.Y * scale),
			math.Sqrt(sumColor.Z * scale),
		}
		myImg.Set(p.x, imageHeight-p.y-1, sumColor.AsColor())
	}
	renderWorker := func(workerSeed int) {
		r := MakeRandExt(workerSeed)
		for {
			p, ok := <-in
			if !ok {
				break
			}
			renderPixel(p, r)
		}
		wg.Done()
	}

	for i := 1; i <= 4; i++ {
		wg.Add(1)
		go renderWorker(seed + i)
	}
	for j := 0; j < imageHeight; j++ {
		for i := 0; i < imageWidth; i++ {
			in <- Pixel{i, j}
		}
	}
	close(in)
	wg.Wait()
	return myImg
}
