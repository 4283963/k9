#!/bin/bash

echo "=========================================="
echo "  数字孪生无尘室系统 - 一键启动脚本"
echo "=========================================="

cleanup() {
    echo ""
    echo "正在停止所有服务..."
    kill $GATEWAY_PID $STREAMER_PID $VIEWER_PID $SIMULATOR_PID 2>/dev/null
    wait 2>/dev/null
    echo "所有服务已停止"
    exit 0
}

trap cleanup SIGINT SIGTERM

echo "[1/5] 检查环境..."

if ! command -v go &> /dev/null; then
    echo "错误: 未安装 Go 语言环境"
    exit 1
fi

if ! command -v node &> /dev/null; then
    echo "错误: 未安装 Node.js 环境"
    exit 1
fi

echo "[2/5] 启动 go-mqtt-gateway..."
cd go-mqtt-gateway
go run main.go &
GATEWAY_PID=$!
sleep 2

echo "[3/5] 启动 data-streamer..."
cd ../data-streamer
go run main.go &
STREAMER_PID=$!
sleep 2

echo "[4/5] 启动 fab-3d-viewer..."
cd ../fab-3d-viewer
npm install 2>/dev/null
npm run dev &
VIEWER_PID=$!
sleep 3

echo "[5/5] 启动 agv-simulator..."
cd ../agv-simulator
npm install 2>/dev/null
npm start &
SIMULATOR_PID=$!

echo ""
echo "=========================================="
echo "  系统启动完成！"
echo "=========================================="
echo "前端地址: http://localhost:5173"
echo "MQTT 端口: 1883"
echo "WebSocket 端口: 8080"
echo "=========================================="
echo ""
echo "按 Ctrl+C 停止所有服务"

wait
