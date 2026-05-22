const mqtt = require('mqtt')
const http = require('http')
const { generatePointCloud, generateAGVStatus } = require('./src/simulator')

const config = {
  mqttBroker: process.env.MQTT_BROKER || 'mqtt://localhost:1883',
  streamerUrl: process.env.STREAMER_URL || 'http://localhost:8080',
  agvCount: parseInt(process.env.AGV_COUNT) || 5,
  scanFrequency: parseInt(process.env.SCAN_FREQUENCY) || 10,
  statusFrequency: parseInt(process.env.STATUS_FREQUENCY) || 5
}

const agvs = []

console.log('==========================================')
console.log('  AGV Simulator')
console.log('==========================================')
console.log(`MQTT Broker: ${config.mqttBroker}`)
console.log(`Streamer URL: ${config.streamerUrl}`)
console.log(`AGV Count: ${config.agvCount}`)
console.log(`Scan Frequency: ${config.scanFrequency} Hz`)
console.log(`Status Frequency: ${config.statusFrequency} Hz`)
console.log('==========================================')

for (let i = 0; i < config.agvCount; i++) {
  agvs.push({
    id: `AGV-${String(i + 1).padStart(3, '0')}`,
    x: -20 + i * 8,
    y: -10 + (i % 3) * 7,
    heading: Math.random() * Math.PI * 2,
    speed: 0.5 + Math.random() * 1.5,
    scanAngle: 0
  })
  console.log(`  ${agvs[i].id}: 初始位置 (${agvs[i].x.toFixed(1)}, ${agvs[i].y.toFixed(1)})`)
}

console.log('==========================================')

const client = mqtt.connect(config.mqttBroker)

client.on('connect', () => {
  console.log('Connected to MQTT broker')
  startSimulation()
})

client.on('error', (err) => {
  console.error('MQTT error:', err)
})

function updateAGV(agv, deltaTime) {
  agv.heading += (Math.random() - 0.5) * 0.1

  const dx = Math.cos(agv.heading) * agv.speed * deltaTime
  const dy = Math.sin(agv.heading) * agv.speed * deltaTime

  agv.x += dx
  agv.y += dy

  if (agv.x > 25 || agv.x < -25) {
    agv.heading = Math.PI - agv.heading
    agv.x = Math.max(-25, Math.min(25, agv.x))
  }
  if (agv.y > 15 || agv.y < -15) {
    agv.heading = -agv.heading
    agv.y = Math.max(-15, Math.min(15, agv.y))
  }

  agv.scanAngle += 0.05
}

function publishPointCloud(agv) {
  const pointCloud = generatePointCloud(agv)
  const topic = `agv/${agv.id}/pointcloud`
  client.publish(topic, pointCloud)
}

function sendAGVStatus(agv) {
  const status = {
    agvId: agv.id,
    x: agv.x,
    y: agv.y,
    z: 0,
    heading: agv.heading,
    speed: agv.speed,
    battery: 80 + Math.random() * 20,
    status: 'running'
  }

  const postData = JSON.stringify(status)

  const url = new URL(`${config.streamerUrl}/api/agv/status/update`)
  const options = {
    hostname: url.hostname,
    port: url.port,
    path: url.pathname,
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      'Content-Length': Buffer.byteLength(postData)
    }
  }

  const req = http.request(options, (res) => {
    if (res.statusCode !== 200) {
      console.error(`Failed to send status for ${agv.id}: ${res.statusCode}`)
    }
  })

  req.on('error', (e) => {
    console.error(`HTTP error for ${agv.id}: ${e.message}`)
  })

  req.write(postData)
  req.end()
}

function startSimulation() {
  let lastTime = Date.now()

  setInterval(() => {
    const now = Date.now()
    const deltaTime = (now - lastTime) / 1000
    lastTime = now

    agvs.forEach(agv => {
      updateAGV(agv, deltaTime)
    })
  }, 1000 / 60)

  setInterval(() => {
    agvs.forEach(agv => {
      publishPointCloud(agv)
    })
  }, 1000 / config.scanFrequency)

  setInterval(() => {
    agvs.forEach(agv => {
      sendAGVStatus(agv)
    })
  }, 1000 / config.statusFrequency)

  console.log('Simulation started')
}
