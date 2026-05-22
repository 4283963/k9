<template>
  <div class="app-container" :class="{ 'has-alarm': hasActiveAlarm }">
    <header class="header">
      <div class="logo">
        <span class="logo-icon">🏭</span>
        <h1>FAB 数字孪生无尘室</h1>
      </div>
      <div class="status-bar">
        <div class="status-item">
          <span class="status-label">连接状态</span>
          <span :class="['status-dot', connected ? 'online' : 'offline']"></span>
          <span class="status-value">{{ connected ? '已连接' : '断开' }}</span>
        </div>
        <div class="status-item">
          <span class="status-label">AGV 数量</span>
          <span class="status-value">{{ agvCount }}</span>
        </div>
        <div class="status-item">
          <span class="status-label">点云总数</span>
          <span class="status-value">{{ pointCount.toLocaleString() }}</span>
        </div>
        <div class="status-item">
          <span class="status-label">帧率</span>
          <span class="status-value">{{ fps }} FPS</span>
        </div>
      </div>
    </header>

    <div v-if="hasActiveAlarm" class="alarm-banner">
      <div class="alarm-flashing">
        <span class="alarm-icon">⚠️</span>
        <span class="alarm-text">检测到入侵！</span>
        <div class="alarm-details">
          <span v-for="alarm in activeAlarms" :key="alarm.fenceId" class="alarm-detail">
            {{ alarm.fenceName }} - {{ alarm.agvId }} ({{ alarm.pointCount }} 点)
          </span>
        </div>
      </div>
      <button class="alarm-dismiss-btn" @click="dismissAllAlarms">清除报警</button>
    </div>

    <main class="main-content">
      <div class="viewer-container">
        <FabScene
          ref="scene"
          :agv-statuses="agvStatuses"
          @fps-update="handleFpsUpdate"
          @point-count-update="handlePointCountUpdate"
          @fence-created="handleFenceCreated"
          @fence-drawing="handleFenceDrawing"
          @alarm="handleAlarm"
        />
      </div>

      <aside class="side-panel">
        <div class="panel-section">
          <h3>电子围栏</h3>
          <div class="fence-controls">
            <button 
              class="btn-primary" 
              @click="startDrawingFence"
              :disabled="isDrawingMode"
            >
              {{ isDrawingMode ? '绘制中...' : '+ 新建围栏' }}
            </button>
            <button 
              v-if="isDrawingMode" 
              class="btn-secondary"
              @click="cancelDrawing"
            >
              取消
            </button>
          </div>
          
          <div v-if="isDrawingMode" class="drawing-hint">
            在 3D 场景中点击并拖动鼠标绘制禁区<br />
            按 ESC 键取消
          </div>

          <div v-if="drawingAABB" class="drawing-preview">
            <div class="preview-title">预览:</div>
            <div>X: {{ drawingAABB.minX.toFixed(1) }} ~ {{ drawingAABB.maxX.toFixed(1) }}</div>
            <div>Y: {{ drawingAABB.minY.toFixed(1) }} ~ {{ drawingAABB.maxY.toFixed(1) }}</div>
            <div>Z: {{ drawingAABB.minZ.toFixed(1) }} ~ {{ drawingAABB.maxZ.toFixed(1) }}</div>
          </div>

          <div class="fence-list" v-if="fences.length > 0">
            <div
              v-for="fence in fences"
              :key="fence.id"
              :class="['fence-item', fence.enabled ? 'enabled' : 'disabled', isAlarming(fence.id) ? 'alarming' : '']"
            >
              <div class="fence-header">
                <span class="fence-name">{{ fence.name }}</span>
                <div class="fence-actions">
                  <button 
                    class="fence-toggle" 
                    @click="toggleFenceEnabled(fence.id, !fence.enabled)"
                    :class="fence.enabled ? 'active' : ''"
                  >
                    {{ fence.enabled ? '开启' : '关闭' }}
                  </button>
                  <button class="fence-delete" @click="deleteFence(fence.id)">×</button>
                </div>
              </div>
              <div class="fence-info">
                <div>范围:</div>
                <div class="fence-coords">
                  X: [{{ fence.aabb.minX.toFixed(1) }}, {{ fence.aabb.maxX.toFixed(1) }}]
                </div>
                <div class="fence-coords">
                  Y: [{{ fence.aabb.minY.toFixed(1) }}, {{ fence.aabb.maxY.toFixed(1) }}]
                </div>
                <div class="fence-coords">
                  Z: [{{ fence.aabb.minZ.toFixed(1) }}, {{ fence.aabb.maxZ.toFixed(1) }}]
                </div>
              </div>
            </div>
          </div>

          <div v-else class="empty-fences">
            暂无围栏，点击"新建围栏"开始绘制
          </div>
        </div>

        <div class="panel-section">
          <h3>AGV 列表</h3>
          <div class="agv-list">
            <div
              v-for="agv in agvStatuses"
              :key="agv.agvId"
              :class="['agv-item', selectedAgv === agv.agvId ? 'selected' : '']"
              @click="toggleAgvSelection(agv.agvId)"
            >
              <div class="agv-header">
                <span class="agv-name">{{ agv.agvId }}</span>
                <span :class="['agv-status', isAgvActive(agv) ? 'active' : 'inactive']">
                  {{ isAgvActive(agv) ? '运行中' : '待机' }}
                </span>
              </div>
              <div class="agv-info">
                <div class="info-row">
                  <span>位置:</span>
                  <span>({{ agv.x.toFixed(1) }}, {{ agv.y.toFixed(1) }}, {{ agv.z.toFixed(1) }})</span>
                </div>
                <div class="info-row">
                  <span>速度:</span>
                  <span>{{ agv.speed.toFixed(2) }} m/s</span>
                </div>
                <div class="info-row">
                  <span>朝向:</span>
                  <span>{{ (agv.heading * 180 / Math.PI).toFixed(0) }}°</span>
                </div>
              </div>
            </div>
          </div>
        </div>

        <div class="panel-section">
          <h3>显示设置</h3>
          <div class="setting-item">
            <label>
              <input type="checkbox" v-model="showGrid" @change="updateSettings" />
              显示网格
            </label>
          </div>
          <div class="setting-item">
            <label>
              <input type="checkbox" v-model="showPointCloud" @change="updateSettings" />
              显示点云
            </label>
          </div>
          <div class="setting-item">
            <label>
              <input type="checkbox" v-model="showAGV" @change="updateSettings" />
              显示 AGV
            </label>
          </div>
          <div class="setting-item">
            <label>
              <input type="checkbox" v-model="autoRotate" @change="updateSettings" />
              自动旋转
            </label>
          </div>
          <div class="setting-item">
            <span>点云大小</span>
            <input type="range" v-model.number="pointSize" min="0.1" max="2" step="0.1" @change="updateSettings" />
            <span>{{ pointSize.toFixed(1) }}</span>
          </div>
        </div>

        <div class="panel-section">
          <h3>视角控制</h3>
          <div class="view-buttons">
            <button @click="setView('top')">俯视图</button>
            <button @click="setView('front')">正视图</button>
            <button @click="setView('side')">侧视图</button>
            <button @click="setView('iso')">透视图</button>
          </div>
        </div>

        <div class="panel-section">
          <h3>连接信息</h3>
          <div class="connection-info">
            <div class="info-row">
              <span>协议:</span>
              <span>二进制 WebSocket</span>
            </div>
            <div class="info-row">
              <span>重连次数:</span>
              <span>{{ reconnectCount }}</span>
            </div>
            <button class="reconnect-btn" @click="manualReconnect" :disabled="connected">
              {{ connected ? '已连接' : '重新连接' }}
            </button>
          </div>
        </div>
      </aside>
    </main>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue'
import FabScene, { type AlarmEvent as SceneAlarmEvent } from './components/FabScene.vue'
import { WebSocketManager, type AGVStatus, type AlarmMessage } from './utils/WebSocketManager'
import type { PointCloudData } from './utils/PointCloudManager'
import type { GeofenceData, AABB } from './utils/GeofenceManager'

interface AlarmEventData {
  fenceId: string
  fenceName: string
  agvId: string
  pointCount: number
  timestamp: number
}

const scene = ref<InstanceType<typeof FabScene> | null>(null)
const connected = ref(false)
const agvCount = ref(0)
const pointCount = ref(0)
const fps = ref(0)
const selectedAgv = ref<string | null>(null)
const reconnectCount = ref(0)
const isDrawingMode = ref(false)
const drawingAABB = ref<AABB | null>(null)

const agvStatuses = ref<AGVStatus[]>([])
const fences = ref<GeofenceData[]>([])
const activeAlarms = ref<AlarmEventData[]>([])

const showGrid = ref(true)
const showPointCloud = ref(true)
const showAGV = ref(true)
const autoRotate = ref(false)
const pointSize = ref(0.5)

let wsManager: WebSocketManager | null = null
const wsUrl = import.meta.env.VITE_WS_URL || 'ws://localhost:8080/ws?binary=true'

const hasActiveAlarm = computed(() => activeAlarms.value.length > 0)

function initWebSocket() {
  wsManager = new WebSocketManager(wsUrl, {
    onPointCloud: handlePointCloud,
    onAGVStatus: handleAGVStatus,
    onAlarm: handleAlarmMessage,
    onConnectionChange: handleConnectionChange
  })
  wsManager.connect()
}

function handlePointCloud(data: { agvId: string; timestamp: number; points: Float32Array; pointCount: number }) {
  if (scene.value) {
    const pcData: PointCloudData = {
      agvId: data.agvId,
      timestamp: data.timestamp,
      points: data.points,
      pointCount: data.pointCount
    }
    scene.value.addPointCloud(pcData)
  }
}

function handleAGVStatus(statuses: AGVStatus[]) {
  agvStatuses.value = statuses
  agvCount.value = statuses.length
}

function handleConnectionChange(isConnected: boolean) {
  connected.value = isConnected
  if (!isConnected) {
    reconnectCount.value++
  }
}

function handleFpsUpdate(value: number) {
  fps.value = value
}

function handlePointCountUpdate(value: number) {
  pointCount.value = value
}

function handleFenceCreated(fence: GeofenceData) {
  fences.value.push(fence)
  isDrawingMode.value = false
  drawingAABB.value = null
  syncFenceToBackend(fence)
}

function handleFenceDrawing(aabb: AABB | null) {
  drawingAABB.value = aabb
}

function handleAlarm(alarm: SceneAlarmEvent) {
  const existing = activeAlarms.value.find(
    a => a.fenceId === alarm.fenceId && a.agvId === alarm.agvId
  )
  if (existing) {
    existing.pointCount = alarm.pointCount
    existing.timestamp = alarm.timestamp
  } else {
    activeAlarms.value.push({
      fenceId: alarm.fenceId,
      fenceName: alarm.fenceName,
      agvId: alarm.agvId,
      pointCount: alarm.pointCount,
      timestamp: alarm.timestamp
    })
  }

  scene.value?.triggerAlarm(alarm.fenceId)
}

function handleAlarmMessage(alarm: AlarmMessage) {
  const existing = activeAlarms.value.find(
    a => a.fenceId === alarm.fenceId && a.agvId === alarm.agvId
  )
  if (existing) {
    existing.pointCount = alarm.pointCount
    existing.timestamp = alarm.timestamp
  } else {
    activeAlarms.value.push({
      fenceId: alarm.fenceId,
      fenceName: alarm.fenceName,
      agvId: alarm.agvId,
      pointCount: alarm.pointCount,
      timestamp: alarm.timestamp
    })
  }

  scene.value?.triggerAlarm(alarm.fenceId)
}

function toggleAgvSelection(agvId: string) {
  selectedAgv.value = selectedAgv.value === agvId ? null : agvId
  if (scene.value) {
    scene.value.focusOnAgv(agvId)
  }
}

function isAgvActive(agv: AGVStatus) {
  return agv.speed > 0.1
}

function isAlarming(fenceId: string) {
  return activeAlarms.value.some(a => a.fenceId === fenceId)
}

function startDrawingFence() {
  const name = `禁区_${fences.value.length + 1}`
  scene.value?.startDrawingFence(name)
  isDrawingMode.value = true
}

function cancelDrawing() {
  scene.value?.cancelDrawing()
  isDrawingMode.value = false
  drawingAABB.value = null
}

function toggleFenceEnabled(id: string, enabled: boolean) {
  const fence = fences.value.find(f => f.id === id)
  if (fence) {
    fence.enabled = enabled
    scene.value?.updateFenceEnabled(id, enabled)
    if (!enabled) {
      activeAlarms.value = activeAlarms.value.filter(a => a.fenceId !== id)
    }
  }
}

function deleteFence(id: string) {
  fences.value = fences.value.filter(f => f.id !== id)
  scene.value?.removeFence(id)
  activeAlarms.value = activeAlarms.value.filter(a => a.fenceId !== id)
}

function dismissAllAlarms() {
  activeAlarms.value.forEach(alarm => {
    scene.value?.clearAlarm(alarm.fenceId)
  })
  activeAlarms.value = []
}

function syncFenceToBackend(fence: GeofenceData) {
  const streamerUrl = import.meta.env.VITE_STREAMER_URL || 'http://localhost:8080'
  fetch(`${streamerUrl}/api/geofence`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(fence)
  }).catch(err => {
    console.warn('Failed to sync fence to backend:', err)
  })
}

function loadFencesFromBackend() {
  const streamerUrl = import.meta.env.VITE_STREAMER_URL || 'http://localhost:8080'
  fetch(`${streamerUrl}/api/geofence`)
    .then(res => res.json())
    .then((loadedFences: GeofenceData[]) => {
      loadedFences.forEach(fence => {
        scene.value?.addFence(fence)
      })
      fences.value = loadedFences
    })
    .catch(err => {
      console.warn('Failed to load fences from backend:', err)
    })
}

function updateSettings() {
  if (scene.value) {
    scene.value.updateSettings({
      showGrid: showGrid.value,
      showPointCloud: showPointCloud.value,
      showAGV: showAGV.value,
      autoRotate: autoRotate.value,
      pointSize: pointSize.value
    })
  }
}

function setView(view: 'top' | 'front' | 'side' | 'iso') {
  if (scene.value) {
    scene.value.setView(view)
  }
}

function manualReconnect() {
  if (wsManager && !connected.value) {
    wsManager.disconnect()
    initWebSocket()
  }
}

onMounted(() => {
  initWebSocket()
  updateSettings()
  setTimeout(loadFencesFromBackend, 1000)
})

onUnmounted(() => {
  if (wsManager) {
    wsManager.disconnect()
  }
})
</script>

<style scoped>
.app-container {
  width: 100%;
  height: 100vh;
  display: flex;
  flex-direction: column;
  background: linear-gradient(135deg, #0a0a0f 0%, #1a1a2e 100%);
}

.app-container.has-alarm {
  animation: alarm-pulse 0.5s infinite alternate;
}

@keyframes alarm-pulse {
  from {
    box-shadow: inset 0 0 20px rgba(255, 0, 0, 0.1);
  }
  to {
    box-shadow: inset 0 0 40px rgba(255, 0, 0, 0.3);
  }
}

.alarm-banner {
  background: linear-gradient(90deg, rgba(255, 68, 68, 0.9), rgba(255, 102, 102, 0.9));
  padding: 12px 24px;
  display: flex;
  justify-content: space-between;
  align-items: center;
  border-bottom: 2px solid #ff4444;
}

.alarm-flashing {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.alarm-icon {
  font-size: 24px;
  animation: flash 0.5s infinite alternate;
}

.alarm-text {
  font-size: 18px;
  font-weight: bold;
  color: white;
  margin-left: 8px;
}

.alarm-details {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  margin-top: 4px;
}

.alarm-detail {
  background: rgba(0, 0, 0, 0.3);
  padding: 4px 8px;
  border-radius: 4px;
  font-size: 12px;
  color: white;
}

@keyframes flash {
  from { opacity: 1; }
  to { opacity: 0.3; }
}

.alarm-dismiss-btn {
  background: rgba(255, 255, 255, 0.2);
  border: 1px solid white;
  color: white;
  padding: 8px 16px;
  border-radius: 4px;
  cursor: pointer;
  transition: all 0.2s;
}

.alarm-dismiss-btn:hover {
  background: rgba(255, 255, 255, 0.3);
}

.header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 12px 24px;
  background: rgba(0, 0, 0, 0.5);
  backdrop-filter: blur(10px);
  border-bottom: 1px solid rgba(0, 255, 255, 0.2);
}

.logo {
  display: flex;
  align-items: center;
  gap: 12px;
}

.logo-icon {
  font-size: 28px;
}

.logo h1 {
  font-size: 20px;
  font-weight: 600;
  background: linear-gradient(90deg, #00ffff, #00ff88);
  -webkit-background-clip: text;
  -webkit-text-fill-color: transparent;
  background-clip: text;
}

.status-bar {
  display: flex;
  gap: 32px;
}

.status-item {
  display: flex;
  align-items: center;
  gap: 8px;
}

.status-label {
  color: #888;
  font-size: 12px;
}

.status-value {
  color: #00ffff;
  font-weight: 600;
  font-size: 14px;
}

.status-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
}

.status-dot.online {
  background: #00ff88;
  box-shadow: 0 0 10px #00ff88;
}

.status-dot.offline {
  background: #ff4444;
  box-shadow: 0 0 10px #ff4444;
}

.main-content {
  flex: 1;
  display: flex;
  overflow: hidden;
}

.viewer-container {
  flex: 1;
  position: relative;
}

.side-panel {
  width: 340px;
  background: rgba(0, 0, 0, 0.3);
  backdrop-filter: blur(10px);
  border-left: 1px solid rgba(0, 255, 255, 0.2);
  padding: 16px;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.panel-section h3 {
  color: #00ffff;
  font-size: 14px;
  margin-bottom: 12px;
  padding-bottom: 8px;
  border-bottom: 1px solid rgba(0, 255, 255, 0.2);
}

.fence-controls {
  display: flex;
  gap: 8px;
  margin-bottom: 12px;
}

.btn-primary {
  flex: 1;
  padding: 10px;
  background: linear-gradient(135deg, #ff4444, #ff6666);
  border: none;
  color: white;
  border-radius: 6px;
  cursor: pointer;
  font-size: 13px;
  font-weight: 600;
  transition: all 0.2s;
}

.btn-primary:hover:not(:disabled) {
  transform: translateY(-2px);
  box-shadow: 0 4px 12px rgba(255, 68, 68, 0.4);
}

.btn-primary:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.btn-secondary {
  padding: 10px 16px;
  background: rgba(255, 255, 255, 0.1);
  border: 1px solid rgba(255, 255, 255, 0.3);
  color: white;
  border-radius: 6px;
  cursor: pointer;
  font-size: 13px;
  transition: all 0.2s;
}

.btn-secondary:hover {
  background: rgba(255, 255, 255, 0.2);
}

.drawing-hint {
  background: rgba(255, 68, 68, 0.1);
  border: 1px dashed rgba(255, 68, 68, 0.5);
  padding: 10px;
  border-radius: 6px;
  font-size: 12px;
  color: #ff9999;
  margin-bottom: 12px;
}

.drawing-preview {
  background: rgba(0, 255, 255, 0.1);
  border: 1px solid rgba(0, 255, 255, 0.3);
  padding: 10px;
  border-radius: 6px;
  font-size: 11px;
  color: #00ffff;
  margin-bottom: 12px;
}

.preview-title {
  font-weight: 600;
  margin-bottom: 4px;
}

.fence-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
  max-height: 250px;
  overflow-y: auto;
}

.fence-item {
  background: rgba(255, 255, 255, 0.03);
  border: 1px solid rgba(255, 68, 68, 0.3);
  border-radius: 8px;
  padding: 12px;
  transition: all 0.2s;
}

.fence-item.enabled {
  border-color: rgba(255, 68, 68, 0.5);
}

.fence-item.disabled {
  opacity: 0.5;
  border-color: rgba(100, 100, 100, 0.3);
}

.fence-item.alarming {
  animation: fence-alarm 0.5s infinite alternate;
}

@keyframes fence-alarm {
  from {
    border-color: rgba(255, 68, 68, 0.5);
    box-shadow: 0 0 0 rgba(255, 68, 68, 0);
  }
  to {
    border-color: rgba(255, 68, 68, 1);
    box-shadow: 0 0 15px rgba(255, 68, 68, 0.5);
  }
}

.fence-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 8px;
}

.fence-name {
  font-weight: 600;
  color: #fff;
  font-size: 13px;
}

.fence-actions {
  display: flex;
  gap: 6px;
}

.fence-toggle {
  padding: 4px 10px;
  border-radius: 10px;
  font-size: 11px;
  border: 1px solid;
  cursor: pointer;
  transition: all 0.2s;
}

.fence-toggle.active {
  background: rgba(0, 255, 136, 0.2);
  border-color: rgba(0, 255, 136, 0.5);
  color: #00ff88;
}

.fence-toggle:not(.active) {
  background: rgba(100, 100, 100, 0.2);
  border-color: rgba(100, 100, 100, 0.5);
  color: #888;
}

.fence-delete {
  width: 24px;
  height: 24px;
  border-radius: 50%;
  background: rgba(255, 68, 68, 0.2);
  border: 1px solid rgba(255, 68, 68, 0.5);
  color: #ff4444;
  cursor: pointer;
  font-size: 14px;
  line-height: 1;
  transition: all 0.2s;
}

.fence-delete:hover {
  background: rgba(255, 68, 68, 0.4);
}

.fence-info {
  font-size: 11px;
  color: #888;
}

.fence-coords {
  font-family: monospace;
  color: #aaa;
}

.empty-fences {
  text-align: center;
  padding: 20px;
  color: #666;
  font-size: 12px;
}

.agv-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
  max-height: 300px;
  overflow-y: auto;
}

.agv-item {
  background: rgba(255, 255, 255, 0.03);
  border: 1px solid rgba(0, 255, 255, 0.1);
  border-radius: 8px;
  padding: 12px;
  cursor: pointer;
  transition: all 0.2s;
}

.agv-item:hover {
  background: rgba(0, 255, 255, 0.1);
  border-color: rgba(0, 255, 255, 0.3);
}

.agv-item.selected {
  background: rgba(0, 255, 255, 0.15);
  border-color: rgba(0, 255, 255, 0.5);
}

.agv-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 8px;
}

.agv-name {
  font-weight: 600;
  color: #fff;
}

.agv-status {
  font-size: 11px;
  padding: 2px 8px;
  border-radius: 10px;
}

.agv-status.active {
  background: rgba(0, 255, 136, 0.2);
  color: #00ff88;
}

.agv-status.inactive {
  background: rgba(255, 170, 0, 0.2);
  color: #ffaa00;
}

.agv-info {
  font-size: 12px;
  color: #888;
}

.info-row {
  display: flex;
  justify-content: space-between;
  margin-top: 4px;
}

.setting-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 8px 0;
  font-size: 13px;
  color: #ccc;
}

.setting-item label {
  display: flex;
  align-items: center;
  gap: 8px;
  cursor: pointer;
}

.setting-item input[type="checkbox"] {
  width: 16px;
  height: 16px;
  cursor: pointer;
  accent-color: #00ffff;
}

.setting-item input[type="range"] {
  flex: 1;
  margin: 0 10px;
  accent-color: #00ffff;
}

.view-buttons {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px;
}

.view-buttons button {
  padding: 10px;
  background: rgba(0, 255, 255, 0.1);
  border: 1px solid rgba(0, 255, 255, 0.3);
  color: #00ffff;
  border-radius: 6px;
  cursor: pointer;
  font-size: 13px;
  transition: all 0.2s;
}

.view-buttons button:hover {
  background: rgba(0, 255, 255, 0.2);
  border-color: rgba(0, 255, 255, 0.5);
}

.connection-info {
  font-size: 12px;
  color: #888;
}

.reconnect-btn {
  width: 100%;
  margin-top: 12px;
  padding: 10px;
  background: rgba(0, 255, 136, 0.2);
  border: 1px solid rgba(0, 255, 136, 0.5);
  color: #00ff88;
  border-radius: 6px;
  cursor: pointer;
  font-size: 13px;
  transition: all 0.2s;
}

.reconnect-btn:hover:not(:disabled) {
  background: rgba(0, 255, 136, 0.3);
}

.reconnect-btn:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}
</style>
