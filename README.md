# TidyPort · 静港

> **仅占 2 MB 内存的 NAS AI 智能影视与文件整理管家**  
> 苏州澹宸 Port 家庭数字铁三角：**远港（HomePort） · 静港（TidyPort） · 影港（CinePort）**

TidyPort · 静港是一款专为 **飞牛 fnOS / 群晖 DSM / 威联通 QNAP / 绿联 / 极空间** 打造的纯 Go 轻量级单容器工具。它用「多信号 AI 语义识别 + 3 条硬门控校验」专治国内资源站脏命名、正片与花絮串台、多版本重复占空间与外挂字幕遗落，并且坚持 **Dry-Run 预览先行、零直接删除、SQLite 事务日志一键 Undo 回滚**。

---

## 核心特性

- **极致轻量（适配老旧双核 NAS）**：纯 Go 单二进制 + 内嵌 Web UI + 纯 Go SQLite（`modernc.org/sqlite`），Docker 镜像仅 **`19 MB`**，群晖 DS218+ 实测常驻内存 **`< 2 MB`**，空闲 CPU `0%`。
- **5 步 AI 语义识别 + 3 条硬门控防误刮**：
  - 还原国内资源站拼音缩写/谐音/拆字（如 `sjb爸爸` → `摔跤吧！爸爸 (2016)`、`xd联盟` → `侠盗联盟 (2017)`、`大丨风杀` → `大风杀 (2025)`）。
  - 区分片名内数字与上映年（`神奇女侠1984` → `(2020)`），剧集自动锚定首季首播年（`鱿鱼游戏 第三季` → `鱿鱼游戏 (2021)/Season 3/`）。
  - **时长/体积/集数硬门控**：拦截 15 MB 花絮误刮成电影，拦截 17 GB 4K 正片误刮成 Fan's Guide，用目录集数精准区分 7 集迷你剧与 56 集长剧。
- **画质择优去重 + 外挂字幕自动抢救**：
  - 按 `2160p > 1080p > 720p`、`MKV/MP4 > RMVB` + 码率体积自动择优保留最佳单版本；自动放行 `-cd1/-cd2` 分段与不同年份翻拍。
  - 外挂 `.ass`/`.srt` 字幕自动跟随重命名，并从旧残余目录抢救孤立字幕。
- **绝对安全感（零误删 + 一键反悔）**：
  - 任何修改前必先 Dry-Run 预览并支持逐条勾选；
  - 重复文件仅移入 `_待清理_隔离区`，绝不直接 `rm`；
  - 每次执行写入 SQLite 事务日志，随时 **一键 Undo 完整还原**；自动保护 PT 硬链接与 `.downloading`/`@eaDir`/`#recycle`。
- **一键生成 NAS 体检战报卡片**：支持导出 PNG 战报图与一键复制文案。

---

## 10 秒一键部署

### 国内高速一键安装（推荐）
```bash
curl -fsSL https://www.szdanchen.cn/dl/tidyport/install.sh | bash
```

### Docker Compose
```bash
curl -fsSL https://www.szdanchen.cn/dl/tidyport/docker-compose.yml -o docker-compose.yml
docker compose up -d
```

启动后浏览器访问：`http://<你的NAS-IP>:18900`

---

## 黄金回归测试

```bash
go test -v ./...
```
内置 12 条源自真实 NAS 脏数据的回归用例与端到端 Dry-Run → Apply → Undo 事务回滚测试。

---

## 生态联动
整理后的片库 100% 符合豆瓣 / TMDB 黄金命名标准，搭配同门 **[CinePort · 影港](https://www.szdanchen.cn)** 即可秒出完美海报墙。
