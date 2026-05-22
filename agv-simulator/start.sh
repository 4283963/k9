#!/bin/bash
echo "=========================================="
echo "  AGV Simulator"
echo "=========================================="

if [ ! -d "node_modules" ]; then
    echo "安装依赖..."
    npm install
fi

echo "启动AGV模拟器..."
npm start
