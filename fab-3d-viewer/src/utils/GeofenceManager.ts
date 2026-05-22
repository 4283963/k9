import * as THREE from 'three'

export interface AABB {
  minX: number
  minY: number
  minZ: number
  maxX: number
  maxY: number
  maxZ: number
}

export interface GeofenceData {
  id: string
  name: string
  aabb: AABB
  color: string
  enabled: boolean
  createdAt: number
}

export interface AlarmEvent {
  fenceId: string
  fenceName: string
  agvId: string
  pointCount: number
  timestamp: number
}

export class GeofenceManager {
  private scene: THREE.Scene
  private fences: Map<string, {
    data: GeofenceData
    mesh: THREE.Group
  }> = new Map()

  private drawingStart: THREE.Vector3 | null = null
  private drawingEnd: THREE.Vector3 | null = null
  private drawingMesh: THREE.Mesh | null = null
  private isDrawing: boolean = false
  private raycaster: THREE.Raycaster
  private groundPlane: THREE.Plane

  private alarmFences: Set<string> = new Set()
  private alarmAnimations: Map<string, number> = new Map()

  constructor(scene: THREE.Scene) {
    this.scene = scene
    this.raycaster = new THREE.Raycaster()
    this.groundPlane = new THREE.Plane(new THREE.Vector3(0, 1, 0), 0)
  }

  startDrawing(mouse: THREE.Vector2, camera: THREE.Camera): boolean {
    this.raycaster.setFromCamera(mouse, camera)
    const intersectPoint = new THREE.Vector3()
    const intersects = this.raycaster.ray.intersectPlane(this.groundPlane, intersectPoint)

    if (intersects) {
      this.isDrawing = true
      this.drawingStart = intersectPoint.clone()
      this.drawingEnd = intersectPoint.clone()

      const geometry = new THREE.BoxGeometry(0.1, 0.1, 0.1)
      const material = new THREE.MeshBasicMaterial({
        color: 0xff4444,
        transparent: true,
        opacity: 0.3,
        wireframe: false
      })
      this.drawingMesh = new THREE.Mesh(geometry, material)
      this.scene.add(this.drawingMesh)

      return true
    }
    return false
  }

  updateDrawing(mouse: THREE.Vector2, camera: THREE.Camera): AABB | null {
    if (!this.isDrawing || !this.drawingStart || !this.drawingMesh) return null

    this.raycaster.setFromCamera(mouse, camera)
    const intersectPoint = new THREE.Vector3()
    const intersects = this.raycaster.ray.intersectPlane(this.groundPlane, intersectPoint)

    if (intersects) {
      this.drawingEnd = intersectPoint.clone()

      const minX = Math.min(this.drawingStart.x, this.drawingEnd.x)
      const maxX = Math.max(this.drawingStart.x, this.drawingEnd.x)
      const minZ = Math.min(this.drawingStart.z, this.drawingEnd.z)
      const maxZ = Math.max(this.drawingStart.z, this.drawingEnd.z)
      const minY = 0
      const maxY = 5

      const width = Math.max(maxX - minX, 0.5)
      const depth = Math.max(maxZ - minZ, 0.5)
      const height = maxY - minY

      this.drawingMesh.geometry.dispose()
      this.drawingMesh.geometry = new THREE.BoxGeometry(width, height, depth)
      this.drawingMesh.position.set(
        (minX + maxX) / 2,
        (minY + maxY) / 2,
        (minZ + maxZ) / 2
      )

      return { minX, minY, minZ, maxX, maxY, maxZ }
    }
    return null
  }

  finishDrawing(name: string): GeofenceData | null {
    if (!this.isDrawing || !this.drawingStart || !this.drawingEnd) {
      this.cleanupDrawing()
      return null
    }

    const aabb: AABB = {
      minX: Math.min(this.drawingStart.x, this.drawingEnd.x),
      maxX: Math.max(this.drawingStart.x, this.drawingEnd.x),
      minY: 0,
      maxY: 5,
      minZ: Math.min(this.drawingStart.z, this.drawingEnd.z),
      maxZ: Math.max(this.drawingStart.z, this.drawingEnd.z)
    }

    const width = Math.max(aabb.maxX - aabb.minX, 0.5)
    const depth = Math.max(aabb.maxZ - aabb.minZ, 0.5)
    const height = aabb.maxY - aabb.minY

    if (width < 1 || depth < 1) {
      this.cleanupDrawing()
      return null
    }

    const fenceData: GeofenceData = {
      id: `fence_${Date.now()}`,
      name: name || `禁区_${this.fences.size + 1}`,
      aabb,
      color: '#ff4444',
      enabled: true,
      createdAt: Date.now()
    }

    this.createFenceMesh(fenceData)
    this.fences.set(fenceData.id, {
      data: fenceData,
      mesh: this.drawingMesh!
    })

    this.isDrawing = false
    this.drawingStart = null
    this.drawingEnd = null
    this.drawingMesh = null

    return fenceData
  }

  private createFenceMesh(data: GeofenceData): THREE.Group {
    const group = new THREE.Group()

    const width = data.aabb.maxX - data.aabb.minX
    const height = data.aabb.maxY - data.aabb.minY
    const depth = data.aabb.maxZ - data.aabb.minZ

    const geometry = new THREE.BoxGeometry(width, height, depth)
    const edges = new THREE.EdgesGeometry(geometry)

    const lineMaterial = new THREE.LineBasicMaterial({
      color: new THREE.Color(data.color),
      linewidth: 2,
      transparent: true,
      opacity: 0.8
    })

    const wireframe = new THREE.LineSegments(edges, lineMaterial)
    group.add(wireframe)

    const faceMaterial = new THREE.MeshBasicMaterial({
      color: new THREE.Color(data.color),
      transparent: true,
      opacity: 0.15,
      side: THREE.DoubleSide,
      depthWrite: false
    })

    const faces = new THREE.Mesh(geometry, faceMaterial)
    group.add(faces)

    group.position.set(
      (data.aabb.minX + data.aabb.maxX) / 2,
      (data.aabb.minY + data.aabb.maxY) / 2,
      (data.aabb.minZ + data.aabb.maxZ) / 2
    )

    const canvas = document.createElement('canvas')
    canvas.width = 256
    canvas.height = 64
    const ctx = canvas.getContext('2d')!
    ctx.fillStyle = 'rgba(255, 68, 68, 0.9)'
    ctx.fillRect(0, 0, 256, 64)
    ctx.font = 'bold 20px Arial'
    ctx.fillStyle = '#ffffff'
    ctx.textAlign = 'center'
    ctx.fillText(data.name, 128, 40)

    const labelTexture = new THREE.CanvasTexture(canvas)
    const labelMaterial = new THREE.SpriteMaterial({
      map: labelTexture,
      transparent: true
    })
    const label = new THREE.Sprite(labelMaterial)
    label.position.y = height / 2 + 0.5
    label.scale.set(3, 0.75, 1)
    group.add(label)

    this.scene.add(group)

    if (this.drawingMesh) {
      this.scene.remove(this.drawingMesh)
      this.drawingMesh.geometry.dispose()
      ;(this.drawingMesh.material as THREE.Material).dispose()
    }

    return group
  }

  addFence(data: GeofenceData): void {
    if (this.fences.has(data.id)) {
      this.removeFence(data.id)
    }

    const mesh = this.createFenceMesh(data)
    this.fences.set(data.id, { data, mesh })
  }

  removeFence(id: string): boolean {
    const fence = this.fences.get(id)
    if (fence) {
      this.scene.remove(fence.mesh)
      fence.mesh.traverse((child) => {
        if (child instanceof THREE.Mesh || child instanceof THREE.LineSegments) {
          child.geometry?.dispose()
          if (child.material) {
            if (Array.isArray(child.material)) {
              child.material.forEach((m) => m.dispose())
            } else {
              child.material.dispose()
            }
          }
        }
      })
      this.fences.delete(id)
      this.alarmFences.delete(id)
      this.alarmAnimations.delete(id)
      return true
    }
    return false
  }

  getFences(): GeofenceData[] {
    return Array.from(this.fences.values()).map((f) => f.data)
  }

  getFence(id: string): GeofenceData | null {
    return this.fences.get(id)?.data || null
  }

  updateFenceEnabled(id: string, enabled: boolean): void {
    const fence = this.fences.get(id)
    if (fence) {
      fence.data.enabled = enabled
      fence.mesh.visible = enabled
      if (!enabled) {
        this.alarmFences.delete(id)
      }
    }
  }

  triggerAlarm(fenceId: string): void {
    const fence = this.fences.get(fenceId)
    if (!fence || !fence.data.enabled) return

    this.alarmFences.add(fenceId)

    if (!this.alarmAnimations.has(fenceId)) {
      this.startAlarmAnimation(fenceId, fence.mesh)
    }
  }

  private startAlarmAnimation(fenceId: string, group: THREE.Group): void {
    let phase = 0
    const animate = () => {
      if (!this.alarmFences.has(fenceId)) {
        this.alarmAnimations.delete(fenceId)
        return
      }

      phase += 0.15
      const opacity = 0.3 + Math.sin(phase) * 0.3

      group.traverse((child) => {
        if (child instanceof THREE.Mesh && child.material instanceof THREE.MeshBasicMaterial) {
          child.material.opacity = Math.max(0.1, opacity)
        }
        if (child instanceof THREE.LineSegments && child.material instanceof THREE.LineBasicMaterial) {
          child.material.opacity = 0.5 + opacity * 0.5
          child.material.color.setHSL(0, 1, 0.3 + Math.abs(Math.sin(phase)) * 0.5)
        }
      })

      this.alarmAnimations.set(fenceId, requestAnimationFrame(animate))
    }
    this.alarmAnimations.set(fenceId, requestAnimationFrame(animate))
  }

  clearAlarm(fenceId: string): void {
    this.alarmFences.delete(fenceId)
    const fence = this.fences.get(fenceId)
    if (fence) {
      fence.mesh.traverse((child) => {
        if (child instanceof THREE.Mesh && child.material instanceof THREE.MeshBasicMaterial) {
          child.material.opacity = 0.15
        }
        if (child instanceof THREE.LineSegments && child.material instanceof THREE.LineBasicMaterial) {
          child.material.opacity = 0.8
          child.material.color.set(fence.data.color)
        }
      })
    }
  }

  clearAllAlarms(): void {
    Array.from(this.alarmFences).forEach((id) => this.clearAlarm(id))
  }

  isAlarming(fenceId: string): boolean {
    return this.alarmFences.has(fenceId)
  }

  getAlarmingFences(): string[] {
    return Array.from(this.alarmFences)
  }

  private cleanupDrawing(): void {
    if (this.drawingMesh) {
      this.scene.remove(this.drawingMesh)
      this.drawingMesh.geometry.dispose()
      ;(this.drawingMesh.material as THREE.Material).dispose()
    }
    this.isDrawing = false
    this.drawingStart = null
    this.drawingEnd = null
    this.drawingMesh = null
  }

  cancelDrawing(): void {
    this.cleanupDrawing()
  }

  getIsDrawing(): boolean {
    return this.isDrawing
  }

  dispose(): void {
    this.clearAllAlarms()
    Array.from(this.fences.keys()).forEach((id) => this.removeFence(id))
    this.cleanupDrawing()
  }
}
