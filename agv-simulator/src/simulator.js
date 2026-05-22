function generatePointCloud(agv, numPoints = 360) {
  const buffer = Buffer.alloc(numPoints * 16)

  for (let i = 0; i < numPoints; i++) {
    const angle = (i / numPoints) * Math.PI * 2 + agv.scanAngle
    const distance = 2 + Math.random() * 8

    const noise = (Math.random() - 0.5) * 0.1

    const x = Math.cos(angle) * (distance + noise)
    const y = Math.sin(angle) * (distance + noise)
    const z = (Math.random() - 0.5) * 0.2
    const intensity = 0.3 + Math.random() * 0.7

    const offset = i * 16
    buffer.writeFloatLE(x, offset)
    buffer.writeFloatLE(y, offset + 4)
    buffer.writeFloatLE(z, offset + 8)
    buffer.writeFloatLE(intensity, offset + 12)
  }

  return buffer
}

function generateAGVStatus(agv) {
  return {
    agvId: agv.id,
    x: agv.x,
    y: agv.y,
    z: 0,
    heading: agv.heading,
    speed: agv.speed,
    battery: 80 + Math.random() * 20,
    status: 'running'
  }
}

module.exports = {
  generatePointCloud,
  generateAGVStatus
}
