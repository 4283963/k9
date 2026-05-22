#!/bin/bash
echo "=========================================="
echo "  Go MQTT Gateway"
echo "=========================================="

if [ ! -d "vendor" ] && [ ! -f "go.sum" ]; then
    echo "下载依赖..."
    go mod tidy
fi

echo "启动网关服务..."
go run main.go
