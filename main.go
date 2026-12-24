package main

import (
	"flag"
	"fmt"
	. "github.com/alexa-infra/rayme/math"
	. "github.com/alexa-infra/rayme/render"
	"image"
	"image/png"
	"log"
	"math"
	"os"
	"runtime"
	"runtime/pprof"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	focalLength = 1.0
	maxDepth    = 50
	distToFocus = 10
	seed        = 99

	// adaptiveCheckEvery re-checks the convergence criterion every N samples
	// past adaptiveMinSamples, rather than after every single sample, since
	// the running variance estimate is too noisy to act on one sample at a
	// time and recomputing it is wasted work between checks.
	adaptiveCheckEvery = 4
	// adaptiveLumFloor keeps the relative-error check from demanding an
	// unreasonably small absolute standard error on near-black pixels, where
	// meanLum is close to zero.
	adaptiveLumFloor = 1e-4
)

var (
	sceneID            = flag.Int("scene", 0, "Scene ID")
	samplesPerPixelVar = flag.Int("samples", 0, "Samples per pixel (upper bound, when -adaptive is set)")
	imageWidthVar      = flag.Int("imagewidth", 0, "Image width in pixels, overriding the scene's default")
	numWorkersVar      = flag.Int("workers", 0, "Number of workers")
	tonemapVar         = flag.String("tonemap", "aces", "Tone mapping operator: \"aces\", \"reinhard\", or \"none\"")
	modeVar            = flag.String("mode", "full", "Render mode: \"full\" (path tracing) or \"albedo\" (unlit surface color at the first hit; fast and noise-free, ignores -tonemap)")
	clampVar           = flag.String("clamp", "indirect", "Firefly clamping: \"indirect\" (limit only light from the second bounce on), \"all\" (limit whole samples; darkens lights and highlights), or \"none\" (unbiased; for references, combine with -adaptive=false and many -samples)")
	clampMax           = flag.Float64("clamp-max", 3.0, "radiance limit for -clamp=all and -clamp=indirect; higher is less biased but noisier")
	debugPixel         = flag.String("debug-pixel", "", "trace every sample's bounce path for one pixel, e.g. \"120,340\" (coordinates as in output.png, origin top-left)")
	adaptive           = flag.Bool("adaptive", true, "stop sampling a pixel early once its running variance converges, instead of always taking -samples samples")
	adaptiveMinSamples = flag.Int("adaptive-min-samples", 8, "samples taken before adaptive sampling is allowed to stop a pixel early")
	adaptiveThreshold  = flag.Float64("adaptive-threshold", 0.05, "stop sampling once the estimated relative standard error of the pixel's mean luminance drops below this")
	cpuProfile         = flag.String("cpuprofile", "", "write a CPU profile to this file (read it with `go tool pprof`)")
	lookFrom           Point3
	lookAt             Point3
	vfov                        = 20.0
	aperture                    = 0.0
	world              Hittable = nil
	lights             Hittable = nil
	bgColor            Vec3
	aspectRatio                 = 16.0 / 9.0
	imageWidth                  = 400
	samplesPerPixel             = 12
	numWorkers                  = 0
	rng                *RandExt = nil
)

func main() {
	flag.Parse()
	rng = MakeRandExt(seed)

	if *cpuProfile != "" {
		f, err := os.Create(*cpuProfile)
		if err != nil {
			log.Fatal(err)
		}
		if err := pprof.StartCPUProfile(f); err != nil {
			log.Fatal(err)
		}
		defer pprof.StopCPUProfile()
	}

	var tonemap func(Vec3) Vec3
	switch *tonemapVar {
	case "aces":
		tonemap = ACESFilm
	case "reinhard":
		tonemap = Reinhard
	case "none":
		tonemap = func(c Vec3) Vec3 { return c }
	default:
		fmt.Printf("unknown tonemap %q, want \"aces\", \"reinhard\", or \"none\"\n", *tonemapVar)
		os.Exit(1)
	}

	radianceClamp := RadianceClamp{Max: *clampMax}
	switch *clampVar {
	case "all":
		radianceClamp.Mode = ClampAll
	case "indirect":
		radianceClamp.Mode = ClampIndirect
	case "none":
		radianceClamp.Mode = ClampNone
	default:
		fmt.Printf("unknown clamp %q, want \"all\", \"indirect\", or \"none\"\n", *clampVar)
		os.Exit(1)
	}
	if radianceClamp.Mode != ClampNone && !(radianceClamp.Max > 0) {
		fmt.Printf("-clamp-max must be positive, got %g\n", radianceClamp.Max)
		os.Exit(1)
	}

	albedoMode := false
	switch *modeVar {
	case "full":
	case "albedo":
		if *debugPixel != "" {
			fmt.Println("-debug-pixel traces light paths, so it can't be used with -mode=albedo")
			os.Exit(1)
		}
		albedoMode = true
		// show surface colors undistorted by a tone curve; lights brighter
		// than 1 just clip
		tonemap = func(c Vec3) Vec3 { return c }
	default:
		fmt.Printf("unknown mode %q, want \"full\" or \"albedo\"\n", *modeVar)
		os.Exit(1)
	}

	if *sceneID == 0 {
		world = randomScene()
		lookFrom = MakePoint3(13, 2, 3)
		lookAt = MakePoint3(0, 0, 0)
		vfov = 20.0
		aperture = 0.1
		bgColor = MakeVec3(0.7, 0.8, 1.0)
		imageWidth = 1200
		samplesPerPixel = 32
	} else if *sceneID == 1 {
		world, lights = twoSpheresScene()
		lookFrom = MakePoint3(13, 7, 3)
		lookAt = MakePoint3(0, 1, 0)
		vfov = 30.0
		aperture = 0.0
		samplesPerPixel = 128
		imageWidth = 640
		bgColor = MakeVec3(0.3, 0.3, 0.3)
	} else if *sceneID == 2 {
		world = earthSphereScene()
		lookFrom = MakePoint3(13, 2, 3)
		lookAt = MakePoint3(0, 0, 0)
		vfov = 20.0
		bgColor = MakeVec3(0.7, 0.8, 1.0)
	} else if *sceneID == 3 {
		world, lights = simpleLight()
		lookFrom = MakePoint3(26, 3, 6)
		lookAt = MakePoint3(0, 0, 0)
		vfov = 20.0
		aperture = 0.0
		bgColor = MakeVec3(0.0, 0.0, 0.0)
		//bgColor = MakeVec3(0.7, 0.8, 1.0)
	} else if *sceneID == 4 {
		world, lights = cornellBox()
		lookFrom = MakePoint3(278, 278, -800)
		lookAt = MakePoint3(278, 278, 0)
		vfov = 40.0
		aperture = 0.0
		bgColor = MakeVec3(0.0, 0.0, 0.0)
		aspectRatio = 1.0
		imageWidth = 500
		samplesPerPixel = 10
	} else if *sceneID == 5 {
		world, lights = meshDemo()
		lookFrom = MakePoint3(6, 6, 6)
		lookAt = MakePoint3(0, 0, 0)
		vfov = 20.0
		aperture = 0.0
		aspectRatio = 1.0
		imageWidth = 500
		bgColor = MakeVec3(0.0, 0.0, 0.0)
	} else if *sceneID == 6 {
		world, lights = sponzaScene()
		lookFrom = MakePoint3(-13, 3, 0)
		lookAt = MakePoint3(15, 3, 0)
		vfov = 60.0
		aperture = 0.0
		aspectRatio = 16.0 / 9.0
		imageWidth = 800
		bgColor = MakeVec3(0.7, 0.8, 1.0)
	} else if *sceneID == 7 {
		world, lights = valkyrieScene()
		lookFrom = MakePoint3(-1, 8.5, 32)
		lookAt = MakePoint3(-1, 8.5, -0.35)
		vfov = 45.0
		aperture = 0.0
		aspectRatio = 16.0 / 9.0
		imageWidth = 600
		bgColor = MakeVec3(0.7, 0.8, 1.0)
	} else {
		fmt.Println("unknown sceneID")
		os.Exit(1)
	}
	if *numWorkersVar > 0 {
		numWorkers = *numWorkersVar
	} else {
		numWorkers = runtime.NumCPU()
	}
	if *samplesPerPixelVar > 0 {
		samplesPerPixel = *samplesPerPixelVar
	}
	if *imageWidthVar > 0 {
		imageWidth = *imageWidthVar
	}
	camera := MakeCamera(lookFrom, lookAt, MakeVec3(0, 1, 0), vfov, aspectRatio, aperture, distToFocus, 0.0, 1.0)

	startFull := time.Now()

	imageHeight := int(float64(imageWidth) / aspectRatio)
	debugX, debugY := parseDebugPixel(*debugPixel, imageHeight)
	myImg := image.NewRGBA64(image.Rect(0, 0, imageWidth, imageHeight))
	zero := MakeVec3(0, 0, 0)
	minSamples := *adaptiveMinSamples
	if minSamples > samplesPerPixel {
		minSamples = samplesPerPixel
	}
	var totalSamples int64
	type Pixel struct {
		x, y int
	}
	in := make(chan int)
	var wg sync.WaitGroup
	renderRow := func(workerId int) {
		rng1 := MakeRandExt(seed + workerId + 1)
		samples := make([]Vec3, samplesPerPixel)
		for {
			rowId, ok := <-in
			if !ok {
				break
			}
			for i := 0; i < imageWidth; i++ {
				p := Pixel{x: i, y: rowId}
				sumColor := zero
				rng1.StratifiedSquare(samples)
				// Welford's online algorithm for the running mean/variance of
				// each sample's luminance, used by the adaptive stopping check
				// below.
				n := 0
				meanLum := 0.0
				m2Lum := 0.0
				for sampleIdx, s := range samples {
					u := pixelSampleCoordinate(p.x, s.X, imageWidth)
					v := pixelSampleCoordinate(p.y, s.Y, imageHeight)
					ray := camera.CastRay(u, v, rng1)
					var rayColor Vec3
					if albedoMode {
						rayColor = GetAlbedo(ray, bgColor, world)
					} else if p.x == debugX && p.y == debugY {
						var trace []BounceInfo
						rayColor, trace = GetRayColorTraced(ray, bgColor, world, lights, maxDepth, radianceClamp, rng1)
						logPixelTrace(sampleIdx, u, v, rayColor, trace)
					} else {
						rayColor = GetRayColor(ray, bgColor, world, lights, maxDepth, radianceClamp, rng1)
					}
					sumColor = sumColor.Add(rayColor)
					n++

					if *adaptive {
						lum := rayColor.Luminance()
						delta := lum - meanLum
						meanLum += delta / float64(n)
						m2Lum += delta * (lum - meanLum)

						if n >= minSamples && n%adaptiveCheckEvery == 0 {
							variance := m2Lum / float64(n-1)
							stderr := math.Sqrt(variance / float64(n))
							if stderr <= *adaptiveThreshold*max(meanLum, adaptiveLumFloor) {
								break
							}
						}
					}
				}
				atomic.AddInt64(&totalSamples, int64(n))
				sumColor = tonemap(sumColor.Mul(1.0 / float64(n)))
				sumColor = MakeVec3(
					math.Sqrt(sumColor.X),
					math.Sqrt(sumColor.Y),
					math.Sqrt(sumColor.Z),
				)
				myImg.Set(p.x, imageHeight-p.y-1, sumColor.AsColor())
			}
		}
		wg.Done()
	}
	for i := 0; i < numWorkers; i++ {
		wg.Add(1)
		go renderRow(i)
	}
	for j := 0; j < imageHeight; j++ {
		in <- j
	}
	close(in)
	wg.Wait()
	fmt.Printf("\nFull time: %9.2f seconds\n", time.Since(startFull).Seconds())
	if *adaptive {
		avgSamples := float64(totalSamples) / float64(imageWidth*imageHeight)
		fmt.Printf("Adaptive sampling: avg %.1f samples/pixel (cap %d)\n", avgSamples, samplesPerPixel)
	}
	outImage, err := os.Create("output.png")
	if err != nil {
		fmt.Println("can't open file to write")
		os.Exit(1)
	}
	err = png.Encode(outImage, myImg)
	if err != nil {
		fmt.Println("can't encode image to png")
		os.Exit(1)
	}
	err = outImage.Close()
	if err != nil {
		fmt.Println("can't close file")
		os.Exit(1)
	}
}

// pixelSampleCoordinate maps a sample within a pixel to the camera viewport.
func pixelSampleCoordinate(pixel int, offset float64, size int) float64 {
	return (float64(pixel) + offset) / float64(size)
}

// parseDebugPixel parses the "-debug-pixel=x,y" flag. Input y is given in
// output.png coordinates (origin top-left); it's converted to the renderer's
// internal bottom-up y so it matches p.y in renderPixel's loop. Returns
// (-1, -1) when debugging is off.
func parseDebugPixel(spec string, imageHeight int) (int, int) {
	if spec == "" {
		return -1, -1
	}
	parts := strings.Split(spec, ",")
	if len(parts) != 2 {
		log.Fatalf("invalid -debug-pixel %q, want \"x,y\"", spec)
	}
	x, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		log.Fatalf("invalid -debug-pixel %q: %v", spec, err)
	}
	yImg, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		log.Fatalf("invalid -debug-pixel %q: %v", spec, err)
	}
	return x, imageHeight - yImg - 1
}

func logPixelTrace(sample int, u, v float64, color Vec3, trace []BounceInfo) {
	log.Printf("debug-pixel sample=%d uv=(%.4f,%.4f) color=(%.3f,%.3f,%.3f)", sample, u, v, color.X, color.Y, color.Z)
	for _, b := range trace {
		if !b.Hit {
			log.Printf("  depth=%d %s", b.Depth, b.Note)
			continue
		}
		log.Printf("  depth=%d dist=%.4f hit=(%.2f,%.2f,%.2f) mat=%s attenuation=(%.3f,%.3f,%.3f) emittedRaw=(%.3f,%.3f,%.3f) emitWeight=%.3f emitted=(%.3f,%.3f,%.3f) direct=(%.3f,%.3f,%.3f) bsdfPdf=%.6f rrProb=%.3f note=%s",
			b.Depth, b.Distance, b.HitPoint.X, b.HitPoint.Y, b.HitPoint.Z, b.MaterialType,
			b.Attenuation.X, b.Attenuation.Y, b.Attenuation.Z,
			b.EmittedRaw.X, b.EmittedRaw.Y, b.EmittedRaw.Z, b.EmitWeight,
			b.Emitted.X, b.Emitted.Y, b.Emitted.Z,
			b.Direct.X, b.Direct.Y, b.Direct.Z,
			b.Pdf, b.RRProb, b.Note)
	}
}

func randomScene() Hittable {
	ground := MakeLambertianTexture(MakeCheckerTexture3d(1.0, MakeVec3(0.2, 0.3, 0.1), MakeVec3(0.9, 0.9, 0.9)))
	glass := MakeDielectric(1.5)

	world := MakeHittableList(
		&Sphere{Center: MakePoint3(0.0, -1000, 0.0), Radius: 1000.0, Material: ground},
	)
	ref := MakePoint3(4, 0.2, 0)
	for a := -11; a < 11; a++ {
		for b := -11; b < 11; b++ {
			chooseMat := rng.Between(0.0, 1.0)
			center := MakePoint3(float64(a)+rng.Between(0.0, 0.9), 0.2, float64(b)+rng.Between(0.0, 0.9))
			if Distance(center, ref) > 0.9 {
				if chooseMat < 0.8 {
					albedo := rng.RandomInUnitSphere()
					mat := MakeLambertianSolidColor(albedo)
					if chooseMat > 0.7 {
						center2 := center.Move(MakeVec3(0, rng.Between(0.0, 0.5), 0.0))
						sphere := &MovingSphere{Center0: center, Center1: center2, Radius: 0.2, Time0: 0.0, Time1: 1.0, Material: mat}
						world.Objects = append(world.Objects, sphere)
					} else {
						sphere := &Sphere{Center: center, Radius: 0.2, Material: mat}
						world.Objects = append(world.Objects, sphere)
					}
				} else if chooseMat > 0.95 {
					albedo := MakeVec3(rng.Between(0.5, 1.0), rng.Between(0.5, 1.0), rng.Between(0.5, 1.0))
					fuzz := rng.Between(0.0, 0.5)
					var mat Material
					if chooseMat > 0.9999 {
						mat = MakeMetal(albedo, fuzz)
					} else {
						mat = MakeGlossy(MakeVec3(0.95, 0.64, 0.54), 0.45)
					}
					sphere := &Sphere{Center: center, Radius: 0.2, Material: mat}
					world.Objects = append(world.Objects, sphere)
				} else {
					sphere := &Sphere{Center: center, Radius: 0.2, Material: glass}
					world.Objects = append(world.Objects, sphere)
				}
			}

		}
	}

	material2 := MakeLambertianSolidColor(MakeVec3(0.4, 0.2, 0.1))
	material3 := MakeMetal(MakeVec3(0.7, 0.6, 0.5), 0.0)
	sphere1 := &Sphere{Center: MakePoint3(0, 1, 0), Radius: 1.0, Material: glass}
	sphere2 := &Sphere{Center: MakePoint3(-4, 1, 0), Radius: 1.0, Material: material2}
	sphere3 := &Sphere{Center: MakePoint3(4, 1, 0), Radius: 1.0, Material: material3}
	world.Objects = append(world.Objects, sphere1)
	world.Objects = append(world.Objects, sphere2)
	world.Objects = append(world.Objects, sphere3)

	bvh := MakeBvhFromList(world, 0.0, 1.0, rng)
	return bvh
}

func twoSpheresScene() (world, light Hittable) {
	red := MakeMetal(MakeVec3(0.9, 0.1, 0.1), 0.1)
	blue := MakeMetal(MakeVec3(0.1, 0.1, 0.9), 0.1)
	checker := MakeCheckerTexture3d(1.0, MakeVec3(0.2, 0.3, 0.1), MakeVec3(0.9, 0.9, 0.9))
	material2 := MakeLambertianTexture(checker)
	lightMat := MakeDiffuseLightFromColor(MakeVec3(15, 15, 15))
	light = &Sphere{Center: MakePoint3(3.0, 25, 1.0), Radius: 3.0, Material: lightMat}
	world = MakeHittableList(
		&Sphere{Center: MakePoint3(0.0, -1000, 0.0), Radius: 1000.0, Material: material2},
		&Sphere{Center: MakePoint3(0.0, 2, 0.0), Radius: 2.0, Material: red},
		&Sphere{Center: MakePoint3(3.0, 1, -1.0), Radius: 1.0, Material: blue},
		light,
	)
	return
}

func earthSphereScene() Hittable {
	tex, err := MakeImageTexture("./earthmap.jpg")
	if err != nil {
		log.Fatal(err)
	}
	material := MakeLambertianTexture(tex)
	world := MakeHittableList(
		&Sphere{Center: MakePoint3(0.0, 0.0, 0.0), Radius: 2.0, Material: material},
	)
	return world
}

func simpleLight() (world, lights Hittable) {
	noise := MakeNoiseTexture(4.0, rng)
	material1 := MakeLambertianTexture(noise)
	difflight := MakeDiffuseLightFromColor(MakeVec3(4, 4, 4))
	lights = MakeRectXZ(-10, -10, 10, 10, 15, nil)
	world = MakeHittableList(
		&Sphere{Center: MakePoint3(0.0, -1000, 0.0), Radius: 1000.0, Material: material1},
		&Sphere{Center: MakePoint3(0.0, 2, 0.0), Radius: 2.0, Material: material1},
		MakeFlipFace(MakeRectXZ(-10, -10, 10, 10, 15, difflight)),
	)
	return
}

func cornellBox() (world, lights Hittable) {
	red := MakeLambertianSolidColor(MakeVec3(0.65, 0.05, 0.05))
	white := MakeLambertianSolidColor(MakeVec3(0.73, 0.73, 0.73))
	green := MakeLambertianSolidColor(MakeVec3(0.12, 0.45, 0.15))
	light := MakeDiffuseLightFromColor(MakeVec3(15, 15, 15))
	// brushed copper: tinted Fresnel reflectance at normal incidence, some
	// roughness so the area light's reflection stays a soft, elongated
	// highlight rather than a sharp mirror image.
	copper := MakeGlossy(MakeVec3(0.95, 0.64, 0.54), 0.45)

	world = MakeHittableList(
		MakeRectYZ(0, 0, 555, 555, 555, green),
		MakeRectYZ(0, 0, 555, 555, 0, red),
		MakeRectXZ(0, 0, 555, 555, 555, white),
		MakeRectXZ(0, 0, 555, 555, 0, white),
		MakeRectXY(0, 0, 555, 555, 555, white),
		MakeFlipFace(MakeRectXZ(213, 227, 343, 332, 554, light)),
		MakeTranslate(
			MakeRotateY(
				MakeBox(MakePoint3(0, 0, 0), MakePoint3(165, 330, 165), white),
				15,
			),
			MakeVec3(265, 0, 295),
		),
		MakeTranslate(
			MakeRotateY(
				MakeBox(MakePoint3(0, 0, 0), MakePoint3(165, 165, 165), copper),
				-18,
			),
			MakeVec3(130, 0, 65),
		),
	)
	lights = MakeHittableList(
		MakeRectXZ(213, 227, 343, 332, 554, nil),
	)
	return
}

// objMaterial builds a Lambertian for one .mtl entry: its diffuse (Kd)
// color, textured with map_Kd when the .mtl lists one (textureFile is the
// on-disk filename relative to dir, resolved separately since it can differ
// from the .mtl entry in case). Every other .mtl property is ignored.
func objMaterial(dir string, kd Vec3, textureFile string) Material {
	if textureFile == "" {
		return MakeLambertianSolidColor(kd)
	}
	tex, err := MakeImageTexture(dir + textureFile)
	if err != nil {
		log.Fatal(err)
	}
	return MakeLambertianTexture(tex)
}

// sponzaMaterial builds a Lambertian for one sponza.mtl entry; see
// objMaterial.
func sponzaMaterial(kd Vec3, textureFile string) Material {
	return objMaterial("./models/sponza/", kd, textureFile)
}

// sponzaMaterials is a static stand-in for parsing sponza.mtl: it hardcodes
// each material's Kd color and map_Kd texture (when present) rather than
// reading the file.
func sponzaMaterials() map[string]Material {
	return map[string]Material{
		"sp_00_luk_mali":   sponzaMaterial(MakeVec3(0.745098, 0.709804, 0.674510), "sp_luk.JPG"),
		"sp_svod_kapitel":  sponzaMaterial(MakeVec3(0.713726, 0.705882, 0.658824), "00_skap.JPG"),
		"sp_01_stub_baza_": sponzaMaterial(MakeVec3(0.784314, 0.784314, 0.784314), ""),
		"sp_01_stub_kut":   sponzaMaterial(MakeVec3(0.737255, 0.709804, 0.670588), "01_STUB.JPG"),
		"sp_00_stup":       sponzaMaterial(MakeVec3(0.737255, 0.709804, 0.670588), "01_STUB.JPG"),
		"sp_01_stub_baza":  sponzaMaterial(MakeVec3(0.800000, 0.784314, 0.749020), "01_S_ba.JPG"),
		"sp_00_luk_mal1":   sponzaMaterial(MakeVec3(0.745098, 0.709804, 0.674510), "01_St_kp.JPG"),
		"sp_01_stub":       sponzaMaterial(MakeVec3(0.737255, 0.709804, 0.670588), "01_STUB.JPG"),
		"sp_01_stup":       sponzaMaterial(MakeVec3(0.827451, 0.800000, 0.768628), "x01_st.JPG"),
		"sp_vijenac":       sponzaMaterial(MakeVec3(0.713726, 0.705882, 0.658824), "00_skap.JPG"),
		"sp_00_svod":       sponzaMaterial(MakeVec3(0.941177, 0.866667, 0.737255), "KAMEN-stup.JPG"),
		"sp_02_reljef":     sponzaMaterial(MakeVec3(0.529412, 0.498039, 0.490196), "reljef.JPG"),
		"sp_01_luk_a":      sponzaMaterial(MakeVec3(0.745098, 0.709804, 0.674510), "sp_luk.JPG"),
		"sp_zid_vani":      sponzaMaterial(MakeVec3(0.627451, 0.572549, 0.560784), "KAMEN.JPG"),
		"sp_01_stup_baza":  sponzaMaterial(MakeVec3(0.800000, 0.784314, 0.749020), "01_S_ba.JPG"),
		"sp_00_zid":        sponzaMaterial(MakeVec3(0.627451, 0.572549, 0.560784), "KAMEN.JPG"),
		"sp_00_prozor":     sponzaMaterial(MakeVec3(1.000000, 1.000000, 1.000000), "prozor1.JPG"),
		"sp_00_vrata_krug": sponzaMaterial(MakeVec3(0.784314, 0.784314, 0.784314), "vrata_kr.JPG"),
		"sp_00_pod":        sponzaMaterial(MakeVec3(0.627451, 0.572549, 0.560784), "KAMEN.JPG"),
		"sp_00_vrata_kock": sponzaMaterial(MakeVec3(0.784314, 0.784314, 0.784314), "vrata_ko.JPG"),
	}
}

func sponzaScene() (world, lights Hittable) {
	mesh, err := LoadObj("./models/sponza/sponza.obj", sponzaMaterials(), rng)
	if err != nil {
		log.Fatal(err)
	}
	world = mesh
	lights = MakeSkyLight()
	return
}

// valkyrieMaterials is a static stand-in for parsing valkyrie_hr-fire.mtl:
// it hardcodes each material's Kd color and map_Kd texture (mat0 only;
// mat1 has none) rather than reading the file.
func valkyrieMaterials() map[string]Material {
	return map[string]Material{
		"mat0": objMaterial("./models/valkyrie_hr/", MakeVec3(0.9, 0.9, 0.9), "valkyrie_hr-fire.png"),
		"mat1": objMaterial("./models/valkyrie_hr/", MakeVec3(0.9, 0.9, 0.9), ""),
	}
}

func valkyrieScene() (world, lights Hittable) {
	mesh, err := LoadObj("./models/valkyrie_hr/valkyrie_hr-fire.obj", valkyrieMaterials(), rng)
	if err != nil {
		log.Fatal(err)
	}
	world = mesh
	lights = MakeSkyLight()
	return
}

func meshDemo() (world, lights Hittable) {
	checker := MakeCheckerTexture3d(1.0, MakeVec3(0.2, 0.3, 0.1), MakeVec3(0.9, 0.9, 0.9))
	material1 := MakeLambertianTexture(checker)
	red := MakeMetal(MakeVec3(0.9, 0.1, 0.1), 0.0)
	difflight := MakeDiffuseLightFromColor(MakeVec3(4, 4, 4))
	mesh := MakeSphereMesh(red, 1, 90, rng)
	lights = MakeHittableList(
		MakeRectXZ(-10, -10, 10, 10, 25, nil),
	)
	world = MakeHittableList(
		&Sphere{Center: MakePoint3(0.0, -1000, 0.0), Radius: 1000.0, Material: material1},
		&Sphere{Center: MakePoint3(2.0, 0.5, 1.0), Radius: 0.5, Material: red},
		MakeTranslate(mesh, MakeVec3(0.5, 1, 1)),
		MakeFlipFace(MakeRectXZ(-10, -10, 10, 10, 25, difflight)),
	)
	return
}
