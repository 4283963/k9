#!/bin/bash
echo "=========================================="
echo "  FAB 3D Viewer"
echo "=========================================="

if [ ! -d "node_modules" ]; then
    echo "安装依赖..."
    npm install
fi

echo "启动前端开发服务器..."
npm run dev
