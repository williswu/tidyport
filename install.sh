#!/usr/bin/env bash
set -euo pipefail

APP_DIR="${TIDYPORT_DIR:-./tidyport}"
PORT="${TIDYPORT_PORT:-18900}"
MEDIA_DIR="${TIDYPORT_MEDIA_DIR:-/volume1/影视}"
PRIMARY_IMAGE="${TIDYPORT_IMAGE:-ghcr.io/williswu/tidyport:latest}"
PULL_TIMEOUT="${TIDYPORT_PULL_TIMEOUT:-60}"

MIRROR_IMAGES=(
  "ghcr.nju.edu.cn/williswu/tidyport:latest"
  "ghcr.m.daocloud.io/williswu/tidyport:latest"
)

echo "=========================================="
echo "  TidyPort · 静港 — NAS AI 智能整理管家"
echo "=========================================="
echo "安装目录 : ${APP_DIR}"
echo "媒体目录 : ${MEDIA_DIR}"
echo "访问端口 : ${PORT}"
echo "目标镜像 : ${PRIMARY_IMAGE}"
echo ""

if ! command -v docker >/dev/null 2>&1; then
  echo "❌ 未检测到 docker 命令，请先在 NAS 套件中心/系统设置中安装并启动 Docker。"
  exit 1
fi

if ! docker info >/dev/null 2>&1; then
  echo "❌ Docker 守护进程未运行或当前用户无权限访问 Docker。"
  echo "   请尝试使用 sudo 运行本脚本，或检查 Docker 服务状态。"
  exit 1
fi

pull_with_timeout() {
  local img="$1"
  if command -v timeout >/dev/null 2>&1; then
    timeout "${PULL_TIMEOUT}" docker pull "$img"
  else
    docker pull "$img"
  fi
}

ensure_image() {
  if docker image inspect "${PRIMARY_IMAGE}" >/dev/null 2>&1 && [ "${TIDYPORT_FORCE_PULL:-0}" != "1" ]; then
    echo "✓ 本地已存在镜像 ${PRIMARY_IMAGE}，跳过拉取（如需强制更新请设置 TIDYPORT_FORCE_PULL=1）"
    return 0
  fi

  if [ "${TIDYPORT_MIRROR:-0}" != "1" ]; then
    echo "⏳ 正在拉取官方镜像 ${PRIMARY_IMAGE}（超时 ${PULL_TIMEOUT}s）..."
    if pull_with_timeout "${PRIMARY_IMAGE}"; then
      echo "✓ 官方镜像拉取成功"
      return 0
    fi
    echo "⚠️  官方源拉取超时或失败，正在自动切换国内镜像加速源..."
  fi

  for mirror in "${MIRROR_IMAGES[@]}"; do
    echo "⏳ 尝试国内镜像: ${mirror} ..."
    if pull_with_timeout "${mirror}"; then
      docker tag "${mirror}" "${PRIMARY_IMAGE}"
      echo "✓ 国内镜像拉取成功并已标记为 ${PRIMARY_IMAGE}"
      return 0
    fi
  done

  echo ""
  echo "❌ 镜像拉取失败，请按以下步骤自检："
  echo "   1. 检查 NAS 网络与 DNS（建议设置 223.5.5.5 或 119.29.29.29）"
  echo "   2. 若有可用代理或私有镜像源，可通过环境变量指定："
  echo "      TIDYPORT_IMAGE=<你的镜像地址> bash install.sh"
  echo "   3. 若网络受限，可先在其它机器 docker save 导出镜像后 docker load 导入 NAS"
  return 1
}

mkdir -p "${APP_DIR}/data"
cat > "${APP_DIR}/docker-compose.yml" <<EOF
services:
  tidyport:
    image: ${PRIMARY_IMAGE}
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

ensure_image

cd "${APP_DIR}"
if docker compose version >/dev/null 2>&1; then
  docker compose up -d --pull never 2>/dev/null || docker compose up -d
else
  docker-compose up -d
fi

echo ""
echo "✅ TidyPort · 静港 已启动！请在浏览器打开: http://<你的NAS-IP>:${PORT}"
echo "   建议首次进入先点击「30 秒零风险只读体检」预览效果，确认后再执行。"
