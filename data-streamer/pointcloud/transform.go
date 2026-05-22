package pointcloud

import "math"

func TransformPoints(points []Point3D, transform [4][4]float32) []Point3D {
	transformed := make([]Point3D, len(points))

	for i, p := range points {
		x := p.X*transform[0][0] + p.Y*transform[0][1] + p.Z*transform[0][2] + transform[0][3]
		y := p.X*transform[1][0] + p.Y*transform[1][1] + p.Z*transform[1][2] + transform[1][3]
		z := p.X*transform[2][0] + p.Y*transform[2][1] + p.Z*transform[2][2] + transform[2][3]

		transformed[i] = Point3D{
			X:         x,
			Y:         y,
			Z:         z,
			Intensity: p.Intensity,
		}
	}

	return transformed
}

func RotateY(points []Point3D, angle float32) []Point3D {
	cosA := float32(math.Cos(float64(angle)))
	sinA := float32(math.Sin(float64(angle)))

	transform := [4][4]float32{
		{cosA, 0, sinA, 0},
		{0, 1, 0, 0},
		{-sinA, 0, cosA, 0},
		{0, 0, 0, 1},
	}

	return TransformPoints(points, transform)
}

func Translate(points []Point3D, dx, dy, dz float32) []Point3D {
	transform := [4][4]float32{
		{1, 0, 0, dx},
		{0, 1, 0, dy},
		{0, 0, 1, dz},
		{0, 0, 0, 1},
	}

	return TransformPoints(points, transform)
}

func MergePointClouds(clouds ...[]Point3D) []Point3D {
	var total int
	for _, c := range clouds {
		total += len(c)
	}

	merged := make([]Point3D, 0, total)
	for _, c := range clouds {
		merged = append(merged, c...)
	}

	return merged
}
