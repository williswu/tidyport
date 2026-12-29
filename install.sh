#!/usr/bin/env bash
set -euo pipefail

APP_DIR="${TIDYPORT_DIR:-./tidyport}"
PORT="${TIDYPORT_PORT:-18900}"
MEDIA_DIR="${TIDYPORT_MEDIA_DIR:-/volume1/影视}"

echo "=========================================="
echo "  TidyPort · 净港 — NAS AI 智能整理管家"
echo "=========================================="
echo "安装目录 : ${APP_DIR}"
echo "媒体目录 : ${MEDIA_DIR}"
echo "访问端口 : ${PORT}"
echo ""

mkdir -p "${APP_DIR}/data"
cat > "${APP_DIR}/docker-compose.yml" <<EOF
services:
  tidyport:
    image: ghcr.io/williswu/tidyport:latest
    container_name: tidyport
    restart: unless-stopped
    ports:
      - "${PORT}:8080"
    environment:
      - TZ=Asia/Shanghai
      - TIDYPORT_DATA_DIR=/data
      - TIDYPORT_MEDIA_DIR=/media
      - TIDYPORT_QUARANTINE_SUBDIR=_待清理_隔离区
    volumes:
      - ${APP_DIR}/data:/data
      - ${MEDIA_DIR}:/media
    mem_limit: 128m
EOF

cd "${APP_DIR}"
if docker compose version >/dev/null 2>&1; then
  docker compose pull || true
  docker compose up -d
else
  docker-compose pull || true
  docker-compose up -d
fi

echo ""
echo "TidyPort · 净港 已启动！请在浏览器打开: http://<你的NAS-IP>:${PORT}"
