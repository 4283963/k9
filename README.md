# 半导体晶圆厂数字孪生无尘室系统

## 项目概述

本项目为半导体晶圆厂构建数字孪生无尘室系统，实现 FAB 厂房的 3D 可视化展示与 AGV 激光雷达点云数据的实时渲染。

## 系统架构

```
┌─────────────┐     ┌─────────────┐     ┌─────────────────┐     ┌────────────────┐
│  AGV LiDAR  │────▶│ MQTT Broker │────▶│ go-mqtt-gateway │────▶│  data-streamer │
└─────────────┘     └─────────────┘     └─────────────────┘     └────────┬───────┘
                                                                           │
                                                                           ▼
                                                                   ┌──────────────┐
                                                                   │   WebSocket  │
                                                                   └───────┬──────┘
                                                                           │
                                                                           ▼
                                                                   ┌──────────────┐
                                                                   │ fab-3d-viewer│
                                                                   │  (Three.js)  │
                                                                   └──────────────┘
```

## 核心模块

### 1. fab-3d-viewer - 前端 3D 可视化展示系统
- 使用 Three.js 渲染 FAB 厂房 3D 场景
- 实时接收 WebSocket 点云数据并渲染
- 支持多 AGV 状态监控
- 提供视角控制、显示设置等交互功能

### 2. go-mqtt-gateway - MQTT 网关服务
- Go 语言开发，高性能
- 订阅 AGV 点云主题
- 解析二进制点云数据
- 转发到 data-streamer 进行处理

### 3. data-streamer - 数据流转服务
- 内置 point-cloud-process 点云处理模块
  - 强度过滤：根据激光强度过滤无效点
  - 距离过滤：根据距离范围过滤
  - 高度过滤：根据 Z 轴范围过滤
  - 体素下采样：减少点云数量，提高渲染性能
  - 离群点移除：去除噪声点
- WebSocket 服务，向客户端推送点云和 AGV 状态

### 4. agv-simulator - AGV 模拟器
- 模拟多台 AGV 在 FAB 内移动
- 生成模拟激光雷达点云数据
- 通过 MQTT 发送二进制点云数据

## 快速开始

### 环境要求

- Go 1.21+
- Node.js 18+
- MQTT Broker (Mosquitto 或 EMQX)

### 方式一：一键启动

```bash
./start-all.sh
```

### 方式二：分模块启动

#### 1. 启动 MQTT Broker

使用 Mosquitto：
```bash
mosquitto -c mosquitto.conf
```

或使用 Docker：
```bash
docker run -d --name mosquitto -p 1883:1883 -v $(pwd)/mosquitto.conf:/mosquitto/config/mosquitto.conf eclipse-mosquitto:2.0
```

#### 2. 启动 data-streamer

```bash
cd data-streamer
./start.sh
```

#### 3. 启动 go-mqtt-gateway

```bash
cd go-mqtt-gateway
./start.sh
```

#### 4. 启动 fab-3d-viewer

```bash
cd fab-3d-viewer
./start.sh
```

#### 5. 启动 agv-simulator (可选，用于测试)

```bash
cd agv-simulator
./start.sh
```

### 访问前端

打开浏览器访问：http://localhost:5173

## 数据格式

### AGV 点云二进制格式

每个点由 4 个 float32 组成 (X, Y, Z, Intensity)，使用小端序：
```
[X1, Y1, Z1, I1, X2, Y2, Z2, I2, ...]
```
- 每个点 16 字节
- 每次扫描约 360-720 个点
- 数据传输频率: 10-30Hz

### MQTT 主题

| 主题 | 描述 | 数据格式 |
|------|------|----------|
| `agv/{agvId}/pointcloud` | AGV 点云数据 | 二进制 |
| `agv/{agvId}/status` | AGV 状态信息 | JSON |

### WebSocket 消息格式

系统支持两种消息格式：**二进制格式**（推荐，高性能）和 **JSON 格式**（兼容）。

#### 连接方式

```
# 二进制格式 (推荐)
ws://localhost:8080/ws?binary=true

# JSON 格式 (兼容旧版本)
ws://localhost:8080/ws
```

---

#### 二进制协议格式 (推荐)

**消息头 (8 字节):**
```
[0-3]  msgType    uint32  消息类型 (1=点云, 2=AGV状态, 3=心跳)
[4-7]  msgSize    uint32  消息总长度 (小端序)
```

**消息类型 1: 点云数据**
```
[8-11]       agvIdLen     uint32  AGV ID 字符串长度
[12-12+N-1]  agvId        bytes   AGV ID 字符串
[12+N-12+N+7] timestamp    uint64  时间戳 (毫秒)
[12+N+8-12+N+11] numPoints uint32  点数量
[12+N+12-...]  points      float32 点数据 (X, Y, Z, Intensity) * N
```

**消息类型 2: AGV 状态**
```
[8-11]       numAGVs      uint32  AGV 数量

重复 N 次:
  [offset+0-3]    agvIdLen   uint32  AGV ID 长度
  [offset+4-4+M-1] agvId     bytes   AGV ID
  [offset+4+M]     x         float32 X 坐标
  [offset+8+M]     y         float32 Y 坐标
  [offset+12+M]    z         float32 Z 坐标
  [offset+16+M]    heading   float32 朝向
  [offset+20+M]    speed     float32 速度
  [offset+24+M]    lastUpdate uint64 最后更新时间
```

**消息类型 3: 心跳**
```
[8-15]  timestamp  uint64  服务器时间戳
```

---

#### JSON 格式 (兼容)

##### 点云消息
```json
{
  "type": "pointcloud",
  "data": {
    "agvId": "AGV-001",
    "timestamp": 1700000000000,
    "points": [
      {"x": 1.0, "y": 2.0, "z": 0.5, "intensity": 0.8}
    ]
  }
}
```

##### AGV 状态消息
```json
{
  "type": "agvStatus",
  "data": [
    {
      "agvId": "AGV-001",
      "x": 10.5,
      "y": -5.2,
      "z": 0,
      "heading": 1.57,
      "speed": 1.2,
      "lastUpdate": 1700000000000
    }
  ]
}
```

## API 接口

### data-streamer

| 路径 | 方法 | 描述 |
|------|------|------|
| `/ws` | GET | WebSocket 连接 |
| `/api/pointcloud` | POST | 接收点云数据 |
| `/api/agv/status` | GET | 获取所有 AGV 状态 |
| `/api/agv/status/update` | POST | 更新 AGV 状态 |
| `/health` | GET | 健康检查 |

## 配置说明

### go-mqtt-gateway 环境变量

```bash
MQTT_BROKER=tcp://localhost:1883      # MQTT Broker 地址
MQTT_TOPIC=agv/+/pointcloud           # 订阅主题
STREAMER_URL=http://localhost:8080/api/pointcloud  # data-streamer 地址
CLIENT_ID=go-mqtt-gateway             # 客户端 ID
```

### data-streamer 环境变量

```bash
PORT=8080  # 服务端口
```

### agv-simulator 环境变量

```bash
MQTT_BROKER=mqtt://localhost:1883     # MQTT Broker 地址
AGV_COUNT=5                            # 模拟 AGV 数量
SCAN_FREQUENCY=10                      # 点云扫描频率 (Hz)
STATUS_FREQUENCY=5                     # 状态更新频率 (Hz)
```

## 前端功能

### 控制面板
- **AGV 列表**：显示所有在线 AGV 及其状态
- **显示设置**：网格、点云、AGV、自动旋转开关
- **点云大小**：调整点云渲染大小
- **视角控制**：快速切换俯视图、正视图、侧视图、透视图

### 实时监控
- 连接状态指示
- 实时点云数量统计
- FPS 帧率显示
- AGV 位置和速度实时更新

## Docker 部署

```bash
docker-compose up -d
```

## 性能优化

### V2.0 重大性能改进

#### 1. 二进制 WebSocket 协议
- **性能提升**: 比 JSON 序列化快 5-10 倍
- **带宽节省**: 点云数据体积减少约 70%
- **零拷贝**: 直接使用 Float32Array，避免对象分配

#### 2. 固定 BufferGeometry 顶点复用
- **无内存泄漏**: 预分配固定大小缓冲区 (10000 点/AGV)
- **零 GC 压力**: 只更新缓冲区内容，不创建新对象
- **setDrawRange**: 动态控制渲染点数

#### 3. WebSocket 高可用
- **心跳检测**: 5 秒心跳，15 秒超时自动重连
- **指数退避**: 重连延迟从 1s 递增到最大 30s
- **连接状态监控**: 实时显示连接状态和重连次数

#### 4. 后端优化
- **sync.Pool 缓冲区复用**: 减少内存分配
- **无锁通道**: 每个客户端独立发送队列
- **消息丢弃策略**: 缓冲区满时丢弃旧消息，避免内存溢出

---

### 点云处理优化
- 体素下采样：减少点云数量，保持关键特征
- 多层过滤：先强度、距离过滤，再下采样，最后去噪
- 增量处理：只处理新增点云数据

### 渲染优化
- 点云复用：避免频繁创建销毁 Three.js 对象
- BufferGeometry：使用高效的顶点缓冲区
- 视锥体裁剪：Three.js 自动处理
- 批量更新：每帧最多处理 3 个点云更新，避免卡顿

### 网络优化
- WebSocket 二进制传输：直接使用 ArrayBuffer，零序列化开销
- 消息合并：高频数据可批量发送
- 增量更新：只发送变化的数据

## 扩展功能建议

1. **历史数据回放**：存储点云数据，支持时间轴回放
2. **碰撞检测**：基于点云数据进行实时碰撞预警
3. **路径规划可视化**：显示 AGV 规划路径
4. **多楼层支持**：支持多层 FAB 切换
5. **告警系统**：异常点云模式识别和告警
6. **数据导出**：支持点云数据导出为 PCD/PLY 格式

## 许可证

MIT License
