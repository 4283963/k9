const MSG_TYPE_POINTCLOUD = 1
const MSG_TYPE_AGV_STATUS = 2
const MSG_TYPE_HEARTBEAT = 3
const MSG_TYPE_ALARM = 4
const HEADER_SIZE = 8

const RECONNECT_DELAY = 1000
const MAX_RECONNECT_DELAY = 30000
const HEARTBEAT_TIMEOUT = 15000

export interface AGVStatus {
  agvId: string
  x: number
  y: number
  z: number
  heading: number
  speed: number
  lastUpdate: number
}

export interface AlarmMessage {
  fenceId: string
  fenceName: string
  agvId: string
  pointCount: number
  timestamp: number
}

export interface PointCloudMessage {
  agvId: string
  timestamp: number
  points: Float32Array
  pointCount: number
}

export interface WebSocketManagerCallbacks {
  onPointCloud?: (data: PointCloudMessage) => void
  onAGVStatus?: (statuses: AGVStatus[]) => void
  onAlarm?: (alarm: AlarmMessage) => void
  onConnectionChange?: (connected: boolean) => void
}

export class WebSocketManager {
  private ws: WebSocket | null = null
  private url: string
  private callbacks: WebSocketManagerCallbacks
  private connected: boolean = false
  private reconnectAttempts: number = 0
  private shouldReconnect: boolean = true
  private lastHeartbeat: number = 0
  private heartbeatCheckInterval: number | null = null

  constructor(url: string, callbacks: WebSocketManagerCallbacks = {}) {
    this.url = url
    this.callbacks = callbacks
  }

  connect(): void {
    this.shouldReconnect = true
    this.establishConnection()
  }

  private establishConnection(): void {
    if (this.ws) {
      this.cleanup()
    }

    try {
      this.ws = new WebSocket(this.url)
      this.ws.binaryType = 'arraybuffer'

      this.ws.onopen = this.onOpen.bind(this)
      this.ws.onmessage = this.onMessage.bind(this)
      this.ws.onerror = this.onError.bind(this)
      this.ws.onclose = this.onClose.bind(this)
    } catch (e) {
      console.error('Failed to create WebSocket:', e)
      this.scheduleReconnect()
    }
  }

  private onOpen(): void {
    console.log('WebSocket connected')
    this.connected = true
    this.reconnectAttempts = 0
    this.lastHeartbeat = Date.now()
    this.callbacks.onConnectionChange?.(true)
    this.startHeartbeatCheck()
  }

  private onMessage(event: MessageEvent): void {
    if (event.data instanceof ArrayBuffer) {
      this.handleBinaryMessage(event.data)
    } else {
      this.handleTextMessage(event.data)
    }
  }

  private handleBinaryMessage(buffer: ArrayBuffer): void {
    if (buffer.byteLength < HEADER_SIZE) {
      return
    }

    const view = new DataView(buffer)
    const msgType = view.getUint32(0, true)
    const msgSize = view.getUint32(4, true)

    if (buffer.byteLength < msgSize) {
      return
    }

    switch (msgType) {
      case MSG_TYPE_POINTCLOUD:
        this.handlePointCloudMessage(view, msgSize)
        break
      case MSG_TYPE_AGV_STATUS:
        this.handleAGVStatusMessage(view, msgSize)
        break
      case MSG_TYPE_HEARTBEAT:
        this.lastHeartbeat = Date.now()
        break
      case MSG_TYPE_ALARM:
        this.handleAlarmMessage(view, msgSize)
        break
    }
  }

  private handlePointCloudMessage(view: DataView, msgSize: number): void {
    let offset = HEADER_SIZE

    const agvIdLen = view.getUint32(offset, true)
    offset += 4

    const agvIdBytes = new Uint8Array(view.buffer, view.byteOffset + offset, agvIdLen)
    const agvId = new TextDecoder().decode(agvIdBytes)
    offset += agvIdLen

    const timestamp = Number(view.getBigUint64(offset, true))
    offset += 8

    const numPoints = view.getUint32(offset, true)
    offset += 4

    const pointsData = new Float32Array(view.buffer, view.byteOffset + offset, numPoints * 4)

    this.callbacks.onPointCloud?.({
      agvId,
      timestamp,
      points: pointsData,
      pointCount: numPoints
    })
  }

  private handleAGVStatusMessage(view: DataView, msgSize: number): void {
    let offset = HEADER_SIZE

    const numAGVs = view.getUint32(offset, true)
    offset += 4

    const statuses: AGVStatus[] = []

    for (let i = 0; i < numAGVs; i++) {
      const agvIdLen = view.getUint32(offset, true)
      offset += 4

      const agvIdBytes = new Uint8Array(view.buffer, view.byteOffset + offset, agvIdLen)
      const agvId = new TextDecoder().decode(agvIdBytes)
      offset += agvIdLen

      const x = view.getFloat32(offset, true)
      offset += 4
      const y = view.getFloat32(offset, true)
      offset += 4
      const z = view.getFloat32(offset, true)
      offset += 4
      const heading = view.getFloat32(offset, true)
      offset += 4
      const speed = view.getFloat32(offset, true)
      offset += 4
      const lastUpdate = Number(view.getBigUint64(offset, true))
      offset += 8

      statuses.push({
        agvId,
        x,
        y,
        z,
        heading,
        speed,
        lastUpdate
      })
    }

    this.callbacks.onAGVStatus?.(statuses)
  }

  private handleAlarmMessage(view: DataView, msgSize: number): void {
    let offset = HEADER_SIZE

    const fenceIdLen = view.getUint32(offset, true)
    offset += 4
    const fenceIdBytes = new Uint8Array(view.buffer, view.byteOffset + offset, fenceIdLen)
    const fenceId = new TextDecoder().decode(fenceIdBytes)
    offset += fenceIdLen

    const fenceNameLen = view.getUint32(offset, true)
    offset += 4
    const fenceNameBytes = new Uint8Array(view.buffer, view.byteOffset + offset, fenceNameLen)
    const fenceName = new TextDecoder().decode(fenceNameBytes)
    offset += fenceNameLen

    const agvIdLen = view.getUint32(offset, true)
    offset += 4
    const agvIdBytes = new Uint8Array(view.buffer, view.byteOffset + offset, agvIdLen)
    const agvId = new TextDecoder().decode(agvIdBytes)
    offset += agvIdLen

    const pointCount = view.getUint32(offset, true)
    offset += 4
    const timestamp = Number(view.getBigUint64(offset, true))
    offset += 8

    this.callbacks.onAlarm?.({
      fenceId,
      fenceName,
      agvId,
      pointCount,
      timestamp
    })
  }

  private handleTextMessage(data: string): void {
    try {
      const message = JSON.parse(data)
      if (message.type === 'pointcloud') {
        const d = message.data
        const points = new Float32Array(d.points.length * 4)
        for (let i = 0; i < d.points.length; i++) {
          const p = d.points[i]
          points[i * 4] = p.x
          points[i * 4 + 1] = p.y
          points[i * 4 + 2] = p.z
          points[i * 4 + 3] = p.intensity
        }
        this.callbacks.onPointCloud?.({
          agvId: d.agvId,
          timestamp: d.timestamp,
          points,
          pointCount: d.points.length
        })
      } else if (message.type === 'agvStatus') {
        this.callbacks.onAGVStatus?.(message.data)
      }
    } catch (e) {
      console.error('Failed to parse text message:', e)
    }
  }

  private onError(event: Event): void {
    console.error('WebSocket error:', event)
  }

  private onClose(event: CloseEvent): void {
    console.log('WebSocket closed:', event.code, event.reason)
    this.connected = false
    this.callbacks.onConnectionChange?.(false)
    this.stopHeartbeatCheck()

    if (this.shouldReconnect) {
      this.scheduleReconnect()
    }
  }

  private scheduleReconnect(): void {
    this.reconnectAttempts++
    const delay = Math.min(
      RECONNECT_DELAY * Math.pow(1.5, this.reconnectAttempts - 1),
      MAX_RECONNECT_DELAY
    )
    console.log(`Reconnecting in ${delay}ms (attempt ${this.reconnectAttempts})`)
    setTimeout(() => {
      if (this.shouldReconnect) {
        this.establishConnection()
      }
    }, delay)
  }

  private startHeartbeatCheck(): void {
    this.stopHeartbeatCheck()
    this.heartbeatCheckInterval = window.setInterval(() => {
      if (this.connected && Date.now() - this.lastHeartbeat > HEARTBEAT_TIMEOUT) {
        console.warn('Heartbeat timeout, reconnecting...')
        this.cleanup()
        this.scheduleReconnect()
      }
    }, 5000)
  }

  private stopHeartbeatCheck(): void {
    if (this.heartbeatCheckInterval !== null) {
      clearInterval(this.heartbeatCheckInterval)
      this.heartbeatCheckInterval = null
    }
  }

  private cleanup(): void {
    if (this.ws) {
      this.ws.onopen = null
      this.ws.onmessage = null
      this.ws.onerror = null
      this.ws.onclose = null
      if (this.ws.readyState === WebSocket.OPEN) {
        this.ws.close()
      }
      this.ws = null
    }
    this.connected = false
  }

  isConnected(): boolean {
    return this.connected
  }

  disconnect(): void {
    this.shouldReconnect = false
    this.stopHeartbeatCheck()
    this.cleanup()
  }
}
