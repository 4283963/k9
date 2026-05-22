package pointcloud

import "math"

type Point3D struct {
	X         float32 `json:"x"`
	Y         float32 `json:"y"`
	Z         float32 `json:"z"`
	Intensity float32 `json:"intensity"`
}

type AABB struct {
	MinX float32 `json:"minX"`
	MinY float32 `json:"minY"`
	MinZ float32 `json:"minZ"`
	MaxX float32 `json:"maxX"`
	MaxY float32 `json:"maxY"`
	MaxZ float32 `json:"maxZ"`
}

type Geofence struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	AABB    AABB   `json:"aabb"`
	Enabled bool   `json:"enabled"`
}

type IntrusionResult struct {
	FenceID    string `json:"fenceId"`
	FenceName  string `json:"fenceName"`
	AGVID      string `json:"agvId"`
	PointCount int    `json:"pointCount"`
}

type FilterConfig struct {
	MinIntensity   float32
	MaxIntensity   float32
	MinDistance    float32
	MaxDistance    float32
	ZMin           float32
	ZMax           float32
	VoxelGridSize  float32
	EnableVoxelGrid bool
}

func DefaultFilterConfig() FilterConfig {
	return FilterConfig{
		MinIntensity:   0.0,
		MaxIntensity:   1.0,
		MinDistance:    0.1,
		MaxDistance:    50.0,
		ZMin:           -10.0,
		ZMax:           10.0,
		VoxelGridSize:  0.05,
		EnableVoxelGrid: true,
	}
}

func DetectIntrusion(points []Point3D, fences []Geofence, agvId string) []IntrusionResult {
	results := make([]IntrusionResult, 0)

	for _, fence := range fences {
		if !fence.Enabled {
			continue
		}

		count := 0
		for _, p := range points {
			if p.X >= fence.AABB.MinX && p.X <= fence.AABB.MaxX &&
				p.Y >= fence.AABB.MinY && p.Y <= fence.AABB.MaxY &&
				p.Z >= fence.AABB.MinZ && p.Z <= fence.AABB.MaxZ {
				count++
			}
		}

		if count > 0 {
			results = append(results, IntrusionResult{
				FenceID:    fence.ID,
				FenceName:  fence.Name,
				AGVID:      agvId,
				PointCount: count,
			})
		}
	}

	return results
}

func FilterPoints(points []Point3D, config FilterConfig) []Point3D {
	filtered := make([]Point3D, 0, len(points))

	for _, p := range points {
		if p.Intensity < config.MinIntensity || p.Intensity > config.MaxIntensity {
			continue
		}

		distance := sqrt32(p.X*p.X + p.Y*p.Y + p.Z*p.Z)
		if distance < config.MinDistance || distance > config.MaxDistance {
			continue
		}

		if p.Z < config.ZMin || p.Z > config.ZMax {
			continue
		}

		filtered = append(filtered, p)
	}

	if config.EnableVoxelGrid && len(filtered) > 0 {
		filtered = VoxelGridDownsample(filtered, config.VoxelGridSize)
	}

	return filtered
}

func VoxelGridDownsample(points []Point3D, voxelSize float32) []Point3D {
	type voxelKey struct {
		x, y, z int32
	}

	voxelMap := make(map[voxelKey][]Point3D)
	invVoxelSize := 1.0 / voxelSize

	for _, p := range points {
		key := voxelKey{
			x: int32(p.X * invVoxelSize),
			y: int32(p.Y * invVoxelSize),
			z: int32(p.Z * invVoxelSize),
		}
		voxelMap[key] = append(voxelMap[key], p)
	}

	downsampled := make([]Point3D, 0, len(voxelMap))

	for _, voxelPoints := range voxelMap {
		if len(voxelPoints) == 0 {
			continue
		}

		var sumX, sumY, sumZ, sumIntensity float32
		for _, p := range voxelPoints {
			sumX += p.X
			sumY += p.Y
			sumZ += p.Z
			sumIntensity += p.Intensity
		}

		count := float32(len(voxelPoints))
		downsampled = append(downsampled, Point3D{
			X:         sumX / count,
			Y:         sumY / count,
			Z:         sumZ / count,
			Intensity: sumIntensity / count,
		})
	}

	return downsampled
}

func sqrt32(x float32) float32 {
	return float32(math.Sqrt(float64(x)))
}

func RemoveOutliers(points []Point3D, neighbors int, threshold float32) []Point3D {
	if len(points) < neighbors {
		return points
	}

	filtered := make([]Point3D, 0, len(points))
	distances := make([]float32, len(points))

	for i, p1 := range points {
		minDists := make([]float32, 0, neighbors)
		for j, p2 := range points {
			if i == j {
				continue
			}
			dx := p1.X - p2.X
			dy := p1.Y - p2.Y
			dz := p1.Z - p2.Z
			dist := sqrt32(dx*dx + dy*dy + dz*dz)

			if len(minDists) < neighbors {
				minDists = append(minDists, dist)
			} else {
				maxIdx := 0
				for k := 1; k < len(minDists); k++ {
					if minDists[k] > minDists[maxIdx] {
						maxIdx = k
					}
				}
				if dist < minDists[maxIdx] {
					minDists[maxIdx] = dist
				}
			}
		}

		var sum float32
		for _, d := range minDists {
			sum += d
		}
		distances[i] = sum / float32(neighbors)
	}

	var mean, std float32
	for _, d := range distances {
		mean += d
	}
	mean /= float32(len(distances))

	for _, d := range distances {
		diff := d - mean
		std += diff * diff
	}
	std = sqrt32(std / float32(len(distances)))

	thresholdValue := mean + threshold*std
	for i, p := range points {
		if distances[i] < thresholdValue {
			filtered = append(filtered, p)
		}
	}

	return filtered
}
