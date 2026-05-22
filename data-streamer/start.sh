#!/bin/bash
echo "=========================================="
echo "  Data Streamer Service"
echo "=========================================="

if [ ! -d "vendor" ] && [ ! -f "go.sum" ]; then
    echo "下载依赖..."
    go mod tidy
fi

echo "启动数据流服务..."
go run main.go
