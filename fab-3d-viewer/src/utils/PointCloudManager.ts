import * as THREE from 'three'

const MAX_POINTS_PER_AGV = 10000
const DEFAULT_POINT_SIZE = 0.5

export interface PointCloudData {
  agvId: string
  timestamp: number
  points: Float32Array
  pointCount: number
}

export class PointCloudManager {
  private scene: THREE.Scene
  private pointClouds: Map<string, {
    points: THREE.Points
    positions: Float32Array
    colors: Float32Array
    currentCount: number
  }> = new Map()

  private pointSize: number = DEFAULT_POINT_SIZE
  private visible: boolean = true

  constructor(scene: THREE.Scene) {
    this.scene = scene
  }

  updatePointCloud(data: PointCloudData): void {
    let pc = this.pointClouds.get(data.agvId)

    if (!pc) {
      pc = this.createPointCloud(data.agvId)
      this.pointClouds.set(data.agvId, pc)
    }

    const count = Math.min(data.pointCount, MAX_POINTS_PER_AGV)

    const positions = pc.positions
    const colors = pc.colors

    const srcPoints = data.points
    for (let i = 0; i < count; i++) {
      const srcIdx = i * 4
      const dstIdx = i * 3

      positions[dstIdx] = srcPoints[srcIdx]
      positions[dstIdx + 1] = srcPoints[srcIdx + 2]
      positions[dstIdx + 2] = srcPoints[srcIdx + 1]

      const intensity = srcPoints[srcIdx + 3]
      colors[dstIdx] = intensity
      colors[dstIdx + 1] = 1 - intensity * 0.5
      colors[dstIdx + 2] = 1
    }

    const geometry = pc.points.geometry
    geometry.setDrawRange(0, count)

    const posAttr = geometry.getAttribute('position') as THREE.BufferAttribute
    const colAttr = geometry.getAttribute('color') as THREE.BufferAttribute
    posAttr.needsUpdate = true
    colAttr.needsUpdate = true

    pc.currentCount = count
    pc.points.visible = this.visible
  }

  private createPointCloud(agvId: string) {
    const geometry = new THREE.BufferGeometry()

    const positions = new Float32Array(MAX_POINTS_PER_AGV * 3)
    const colors = new Float32Array(MAX_POINTS_PER_AGV * 3)

    geometry.setAttribute('position', new THREE.BufferAttribute(positions, 3))
    geometry.setAttribute('color', new THREE.BufferAttribute(colors, 3))
    geometry.setDrawRange(0, 0)

    const material = new THREE.PointsMaterial({
      size: this.pointSize,
      vertexColors: true,
      transparent: true,
      opacity: 0.9,
      sizeAttenuation: true,
      depthWrite: false
    })

    const points = new THREE.Points(geometry, material)
    points.frustumCulled = false
    points.matrixAutoUpdate = false
    points.matrixWorldNeedsUpdate = true

    this.scene.add(points)

    return { points, positions, colors, currentCount: 0 }
  }

  setPointSize(size: number): void {
    this.pointSize = size
    this.pointClouds.forEach(pc => {
      ;(pc.points.material as THREE.PointsMaterial).size = size
    })
  }

  setVisible(visible: boolean): void {
    this.visible = visible
    this.pointClouds.forEach(pc => {
      pc.points.visible = visible
    })
  }

  getTotalPointCount(): number {
    let total = 0
    this.pointClouds.forEach(pc => {
      total += pc.currentCount
    })
    return total
  }

  removeAGV(agvId: string): void {
    const pc = this.pointClouds.get(agvId)
    if (pc) {
      this.scene.remove(pc.points)
      pc.points.geometry.dispose()
      ;(pc.points.material as THREE.Material).dispose()
      this.pointClouds.delete(agvId)
    }
  }

  clear(): void {
    this.pointClouds.forEach((_, agvId) => {
      this.removeAGV(agvId)
    })
    this.pointClouds.clear()
  }

  dispose(): void {
    this.clear()
  }
}
