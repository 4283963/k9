<template>
  <div ref="container" class="scene-container" :class="{ 'drawing-mode': isDrawingMode }"></div>
</template>

<script setup lang="ts">
import { ref, onMounted, onUnmounted } from 'vue'
import * as THREE from 'three'
import { OrbitControls } from 'three/addons/controls/OrbitControls.js'
import { PointCloudManager, PointCloudData } from '../utils/PointCloudManager'
import { GeofenceManager, GeofenceData, AABB } from '../utils/GeofenceManager'

export interface AGVStatus {
  agvId: string
  x: number
  y: number
  z: number
  heading: number
  speed: number
  lastUpdate: number
}

export interface AlarmEvent {
  fenceId: string
  fenceName: string
  agvId: string
  pointCount: number
  timestamp: number
}

const props = defineProps<{
  agvStatuses: AGVStatus[]
}>()

const emit = defineEmits<{
  (e: 'fps-update', value: number): void
  (e: 'point-count-update', value: number): void
  (e: 'fence-created', fence: GeofenceData): void
  (e: 'fence-drawing', aabb: AABB | null): void
  (e: 'alarm', event: AlarmEvent): void
}>()

const container = ref<HTMLDivElement | null>(null)
const isDrawingMode = ref(false)

let scene: THREE.Scene
let camera: THREE.PerspectiveCamera
let renderer: THREE.WebGLRenderer
let controls: OrbitControls
let animationId: number
let frameCount = 0
let lastFpsUpdate = 0
let pointCloudManager: PointCloudManager | null = null
let geofenceManager: GeofenceManager | null = null

const settings = {
  showGrid: true,
  showPointCloud: true,
  showAGV: true,
  autoRotate: false,
  pointSize: 0.5
}

const agvMeshes: Record<string, THREE.Group> = {}
let fabGroup: THREE.Group
let gridHelper: THREE.GridHelper

const pendingPointClouds: PointCloudData[] = []
let pendingPointCloudsLock = false

let currentDrawingFence: { name: string } | null = null

function init() {
  scene = new THREE.Scene()
  scene.background = new THREE.Color(0x0a0a0f)
  scene.fog = new THREE.Fog(0x0a0a0f, 50, 200)

  const aspect = container.value!.clientWidth / container.value!.clientHeight
  camera = new THREE.PerspectiveCamera(60, aspect, 0.1, 1000)
  camera.position.set(30, 25, 30)

  renderer = new THREE.WebGLRenderer({ antialias: true, powerPreference: 'high-performance' })
  renderer.setSize(container.value!.clientWidth, container.value!.clientHeight)
  renderer.setPixelRatio(Math.min(window.devicePixelRatio, 2))
  renderer.shadowMap.enabled = true
  renderer.shadowMap.type = THREE.PCFSoftShadowMap
  container.value!.appendChild(renderer.domElement)

  controls = new OrbitControls(camera, renderer.domElement)
  controls.enableDamping = true
  controls.dampingFactor = 0.05
  controls.maxPolarAngle = Math.PI / 2.1
  controls.minDistance = 5
  controls.maxDistance = 100

  createLighting()
  createFabEnvironment()
  createGrid()

  pointCloudManager = new PointCloudManager(scene)
  pointCloudManager.setPointSize(settings.pointSize)
  pointCloudManager.setVisible(settings.showPointCloud)

  geofenceManager = new GeofenceManager(scene)

  renderer.domElement.addEventListener('mousedown', onMouseDown)
  renderer.domElement.addEventListener('mousemove', onMouseMove)
  renderer.domElement.addEventListener('mouseup', onMouseUp)
  renderer.domElement.addEventListener('mouseleave', onMouseLeave)
  window.addEventListener('resize', onWindowResize)
  window.addEventListener('keydown', onKeyDown)
}

function onMouseDown(event: MouseEvent) {
  if (event.button !== 0 || !isDrawingMode.value || !geofenceManager) return

  const mouse = getMousePosition(event)
  controls.enabled = false

  if (geofenceManager.startDrawing(mouse, camera)) {
    currentDrawingFence = { name: '' }
  }
}

function onMouseMove(event: MouseEvent) {
  if (!geofenceManager || !geofenceManager.getIsDrawing()) return

  const mouse = getMousePosition(event)
  const aabb = geofenceManager.updateDrawing(mouse, camera)
  emit('fence-drawing', aabb)
}

function onMouseUp(event: MouseEvent) {
  if (event.button !== 0 || !geofenceManager) return

  if (geofenceManager.getIsDrawing()) {
    controls.enabled = true
    isDrawingMode.value = false

    if (currentDrawingFence) {
      const fence = geofenceManager.finishDrawing(currentDrawingFence.name)
      if (fence) {
        emit('fence-created', fence)
      }
      currentDrawingFence = null
    }
  }
}

function onMouseLeave(event: MouseEvent) {
  if (geofenceManager && geofenceManager.getIsDrawing()) {
    geofenceManager.cancelDrawing()
    controls.enabled = true
    isDrawingMode.value = false
    emit('fence-drawing', null)
  }
}

function onKeyDown(event: KeyboardEvent) {
  if (event.key === 'Escape' && geofenceManager) {
    if (geofenceManager.getIsDrawing()) {
      geofenceManager.cancelDrawing()
      controls.enabled = true
      isDrawingMode.value = false
      emit('fence-drawing', null)
    }
  }
}

function getMousePosition(event: MouseEvent): THREE.Vector2 {
  const rect = renderer.domElement.getBoundingClientRect()
  return new THREE.Vector2(
    ((event.clientX - rect.left) / rect.width) * 2 - 1,
    -((event.clientY - rect.top) / rect.height) * 2 + 1
  )
}

function startDrawingFence(name: string) {
  if (!geofenceManager) return
  currentDrawingFence = { name: name || `禁区_${Date.now()}` }
  isDrawingMode.value = true
  controls.enabled = true
}

function cancelDrawing() {
  if (geofenceManager) {
    geofenceManager.cancelDrawing()
    emit('fence-drawing', null)
  }
  isDrawingMode.value = false
  controls.enabled = true
}

function addFence(fence: GeofenceData) {
  geofenceManager?.addFence(fence)
}

function removeFence(id: string) {
  geofenceManager?.removeFence(id)
}

function updateFenceEnabled(id: string, enabled: boolean) {
  geofenceManager?.updateFenceEnabled(id, enabled)
}

function triggerAlarm(fenceId: string) {
  geofenceManager?.triggerAlarm(fenceId)
}

function clearAlarm(fenceId: string) {
  geofenceManager?.clearAlarm(fenceId)
}

function getFences(): GeofenceData[] {
  return geofenceManager?.getFences() || []
}

function createLighting() {
  const ambientLight = new THREE.AmbientLight(0x404050, 0.5)
  scene.add(ambientLight)

  const mainLight = new THREE.DirectionalLight(0xffffff, 1)
  mainLight.position.set(20, 30, 20)
  mainLight.castShadow = true
  mainLight.shadow.mapSize.width = 2048
  mainLight.shadow.mapSize.height = 2048
  mainLight.shadow.camera.near = 0.5
  mainLight.shadow.camera.far = 100
  mainLight.shadow.camera.left = -50
  mainLight.shadow.camera.right = 50
  mainLight.shadow.camera.top = 50
  mainLight.shadow.camera.bottom = -50
  scene.add(mainLight)

  const fillLight = new THREE.DirectionalLight(0x00ffff, 0.3)
  fillLight.position.set(-20, 10, -20)
  scene.add(fillLight)

  const rimLight = new THREE.DirectionalLight(0xff00ff, 0.2)
  rimLight.position.set(0, 20, -30)
  scene.add(rimLight)
}

function createFabEnvironment() {
  fabGroup = new THREE.Group()

  const floorGeometry = new THREE.PlaneGeometry(60, 40)
  const floorMaterial = new THREE.MeshStandardMaterial({
    color: 0x1a1a2e,
    roughness: 0.8,
    metalness: 0.2
  })
  const floor = new THREE.Mesh(floorGeometry, floorMaterial)
  floor.rotation.x = -Math.PI / 2
  floor.receiveShadow = true
  fabGroup.add(floor)

  const wallMaterial = new THREE.MeshStandardMaterial({
    color: 0x2a2a3e,
    roughness: 0.7,
    metalness: 0.3,
    transparent: true,
    opacity: 0.8
  })

  const backWall = new THREE.Mesh(
    new THREE.BoxGeometry(60, 10, 0.3),
    wallMaterial
  )
  backWall.position.set(0, 5, -20)
  backWall.receiveShadow = true
  fabGroup.add(backWall)

  const leftWall = new THREE.Mesh(
    new THREE.BoxGeometry(0.3, 10, 40),
    wallMaterial
  )
  leftWall.position.set(-30, 5, 0)
  leftWall.receiveShadow = true
  fabGroup.add(leftWall)

  const rightWall = new THREE.Mesh(
    new THREE.BoxGeometry(0.3, 10, 40),
    wallMaterial
  )
  rightWall.position.set(30, 5, 0)
  rightWall.receiveShadow = true
  fabGroup.add(rightWall)

  createEquipment()
  createCeilingLights()

  scene.add(fabGroup)
}

function createEquipment() {
  const equipmentMaterial = new THREE.MeshStandardMaterial({
    color: 0x3a3a4e,
    roughness: 0.5,
    metalness: 0.7
  })

  const accentMaterial = new THREE.MeshStandardMaterial({
    color: 0x00ffff,
    emissive: 0x00ffff,
    emissiveIntensity: 0.3
  })

  for (let i = 0; i < 6; i++) {
    const equipment = new THREE.Group()

    const base = new THREE.Mesh(
      new THREE.BoxGeometry(4, 3, 3),
      equipmentMaterial
    )
    base.castShadow = true
    base.receiveShadow = true
    equipment.add(base)

    const screen = new THREE.Mesh(
      new THREE.BoxGeometry(2, 1.2, 0.1),
      accentMaterial
    )
    screen.position.set(0, 0.5, 1.55)
    equipment.add(screen)

    const statusLight = new THREE.Mesh(
      new THREE.SphereGeometry(0.15, 16, 16),
      new THREE.MeshStandardMaterial({
        color: 0x00ff88,
        emissive: 0x00ff88,
        emissiveIntensity: 0.8
      })
    )
    statusLight.position.set(1.5, 1.2, 0)
    equipment.add(statusLight)

    equipment.position.set(-20 + i * 8, 1.5, -15)
    fabGroup.add(equipment)
  }

  for (let i = 0; i < 6; i++) {
    const equipment = new THREE.Group()

    const base = new THREE.Mesh(
      new THREE.BoxGeometry(4, 3, 3),
      equipmentMaterial
    )
    base.castShadow = true
    base.receiveShadow = true
    equipment.add(base)

    const screen = new THREE.Mesh(
      new THREE.BoxGeometry(2, 1.2, 0.1),
      accentMaterial
    )
    screen.position.set(0, 0.5, -1.55)
    equipment.add(screen)

    const statusLight = new THREE.Mesh(
      new THREE.SphereGeometry(0.15, 16, 16),
      new THREE.MeshStandardMaterial({
        color: 0x00ff88,
        emissive: 0x00ff88,
        emissiveIntensity: 0.8
      })
    )
    statusLight.position.set(1.5, 1.2, 0)
    equipment.add(statusLight)

    equipment.position.set(-20 + i * 8, 1.5, 15)
    fabGroup.add(equipment)
  }
}

function createCeilingLights() {
  const lightMaterial = new THREE.MeshStandardMaterial({
    color: 0xffffff,
    emissive: 0xffffff,
    emissiveIntensity: 0.5
  })

  for (let x = -20; x <= 20; x += 10) {
    for (let z = -15; z <= 15; z += 10) {
      const lightPanel = new THREE.Mesh(
        new THREE.BoxGeometry(6, 0.2, 2),
        lightMaterial
      )
      lightPanel.position.set(x, 9.8, z)
      fabGroup.add(lightPanel)
    }
  }
}

function createGrid() {
  gridHelper = new THREE.GridHelper(60, 60, 0x00ffff, 0x1a1a3e)
  gridHelper.position.y = 0.01
  gridHelper.material.opacity = 0.3
  gridHelper.material.transparent = true
  scene.add(gridHelper)
}

function createAGVMesh(agvId: string): THREE.Group {
  const agvGroup = new THREE.Group()

  const bodyMaterial = new THREE.MeshStandardMaterial({
    color: 0x00aaff,
    metalness: 0.8,
    roughness: 0.2
  })

  const body = new THREE.Mesh(
    new THREE.BoxGeometry(1.5, 0.6, 1),
    bodyMaterial
  )
  body.position.y = 0.3
  body.castShadow = true
  agvGroup.add(body)

  const topMaterial = new THREE.MeshStandardMaterial({
    color: 0x00ffff,
    emissive: 0x00ffff,
    emissiveIntensity: 0.3
  })
  const top = new THREE.Mesh(
    new THREE.BoxGeometry(1.2, 0.2, 0.8),
    topMaterial
  )
  top.position.y = 0.7
  agvGroup.add(top)

  const wheelMaterial = new THREE.MeshStandardMaterial({
    color: 0x222222
  })
  const wheelPositions = [
    [-0.5, 0.15, 0.4],
    [0.5, 0.15, 0.4],
    [-0.5, 0.15, -0.4],
    [0.5, 0.15, -0.4]
  ]
  wheelPositions.forEach(pos => {
    const wheel = new THREE.Mesh(
      new THREE.CylinderGeometry(0.15, 0.15, 0.1, 16),
      wheelMaterial
    )
    wheel.rotation.z = Math.PI / 2
    wheel.position.set(pos[0], pos[1], pos[2])
    agvGroup.add(wheel)
  })

  const scanner = new THREE.Mesh(
    new THREE.CylinderGeometry(0.1, 0.1, 0.3, 16),
    new THREE.MeshStandardMaterial({
      color: 0xff00ff,
      emissive: 0xff00ff,
      emissiveIntensity: 0.5
    })
  )
  scanner.position.y = 0.95
  agvGroup.add(scanner)

  const canvas = document.createElement('canvas')
  canvas.width = 128
  canvas.height = 32
  const ctx = canvas.getContext('2d')!
  ctx.fillStyle = 'rgba(0, 0, 0, 0.8)'
  ctx.fillRect(0, 0, 128, 32)
  ctx.font = 'bold 20px Arial'
  ctx.fillStyle = '#00ffff'
  ctx.textAlign = 'center'
  ctx.fillText(agvId, 64, 23)

  const labelTexture = new THREE.CanvasTexture(canvas)
  const labelMaterial = new THREE.SpriteMaterial({ map: labelTexture })
  const label = new THREE.Sprite(labelMaterial)
  label.position.y = 1.8
  label.scale.set(2, 0.5, 1)
  agvGroup.add(label)

  return agvGroup
}

function updateAGVMeshes() {
  if (!settings.showAGV) {
    Object.values(agvMeshes).forEach(mesh => {
      mesh.visible = false
    })
    return
  }

  props.agvStatuses.forEach(agv => {
    if (!agvMeshes[agv.agvId]) {
      agvMeshes[agv.agvId] = createAGVMesh(agv.agvId)
      scene.add(agvMeshes[agv.agvId])
    }

    const mesh = agvMeshes[agv.agvId]
    mesh.visible = true
    mesh.position.set(agv.x, 0, agv.y)
    mesh.rotation.y = agv.heading
  })

  Object.keys(agvMeshes).forEach(agvId => {
    if (!props.agvStatuses.find(a => a.agvId === agvId)) {
      scene.remove(agvMeshes[agvId])
      delete agvMeshes[agvId]
    }
  })
}

function processPendingPointClouds() {
  if (pendingPointClouds.length === 0 || !pointCloudManager) return

  pendingPointCloudsLock = true
  const batch = pendingPointClouds.splice(0, Math.min(pendingPointClouds.length, 3))
  pendingPointCloudsLock = false

  for (const data of batch) {
    pointCloudManager.updatePointCloud(data)
  }
}

function addPointCloud(data: PointCloudData) {
  if (pendingPointCloudsLock) {
    pendingPointClouds.push(data)
    return
  }
  pendingPointClouds.push(data)
  if (pendingPointClouds.length > 10) {
    pendingPointClouds.shift()
  }
}

function animate() {
  animationId = requestAnimationFrame(animate)

  controls.autoRotate = settings.autoRotate
  controls.autoRotateSpeed = 0.5
  controls.update()

  updateAGVMeshes()
  processPendingPointClouds()

  if (gridHelper) {
    gridHelper.visible = settings.showGrid
  }

  renderer.render(scene, camera)

  frameCount++
  const now = performance.now()
  if (now - lastFpsUpdate >= 1000) {
    emit('fps-update', frameCount)
    frameCount = 0
    lastFpsUpdate = now
  }

  if (pointCloudManager) {
    emit('point-count-update', pointCloudManager.getTotalPointCount())
  }
}

function onWindowResize() {
  camera.aspect = container.value!.clientWidth / container.value!.clientHeight
  camera.updateProjectionMatrix()
  renderer.setSize(container.value!.clientWidth, container.value!.clientHeight)
}

function updateSettings(newSettings: Partial<typeof settings>) {
  Object.assign(settings, newSettings)
  if (pointCloudManager) {
    pointCloudManager.setPointSize(settings.pointSize)
    pointCloudManager.setVisible(settings.showPointCloud)
  }
}

function setView(view: 'top' | 'front' | 'side' | 'iso') {
  const positions = {
    top: [0, 50, 0.01] as [number, number, number],
    front: [0, 15, 50] as [number, number, number],
    side: [50, 15, 0] as [number, number, number],
    iso: [30, 25, 30] as [number, number, number]
  }

  if (positions[view]) {
    camera.position.set(...positions[view])
    controls.target.set(0, 0, 0)
    controls.update()
  }
}

function focusOnAgv(agvId: string) {
  const agv = props.agvStatuses.find(a => a.agvId === agvId)
  if (agv) {
    controls.target.set(agv.x, 0, agv.y)
    camera.position.set(agv.x + 10, 8, agv.y + 10)
    controls.update()
  }
}

defineExpose({
  updateSettings,
  setView,
  focusOnAgv,
  addPointCloud,
  startDrawingFence,
  cancelDrawing,
  addFence,
  removeFence,
  updateFenceEnabled,
  triggerAlarm,
  clearAlarm,
  getFences,
  isDrawingMode
})

onMounted(() => {
  init()
  animate()
})

onUnmounted(() => {
  cancelAnimationFrame(animationId)
  renderer.domElement.removeEventListener('mousedown', onMouseDown)
  renderer.domElement.removeEventListener('mousemove', onMouseMove)
  renderer.domElement.removeEventListener('mouseup', onMouseUp)
  renderer.domElement.removeEventListener('mouseleave', onMouseLeave)
  window.removeEventListener('resize', onWindowResize)
  window.removeEventListener('keydown', onKeyDown)
  if (geofenceManager) {
    geofenceManager.dispose()
  }
  if (pointCloudManager) {
    pointCloudManager.dispose()
  }
  if (renderer) {
    renderer.dispose()
  }
})
</script>

<style scoped>
.scene-container {
  width: 100%;
  height: 100%;
}

.scene-container.drawing-mode {
  cursor: crosshair !important;
}

.scene-container.drawing-mode :deep(canvas) {
  cursor: crosshair !important;
}
</style>
