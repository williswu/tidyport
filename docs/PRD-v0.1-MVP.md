# PRD v0.1 — TidyPort · 静港（Phase 1 Docker MVP）

> **正式品牌**：**TidyPort · 静港**（`tidyport`）  
> **所属公司**：苏州澹宸信息科技有限公司  
> **生态矩阵**：`HomePort` + `CinePort · 影港` + **`TidyPort · 静港`**（「Port 家庭数字铁三角」）  
> **正式仓库目录**：`/Users/weiwu/projects/tidyport`

---

## 1. 背景与核心痛点

传统 NAS 影视整理/刮削工具（如 MoviePilot、MediaMaster、TinyMediaManager）面对国内用户的真实存量片库时存在大量盲区：
1. **国内资源站脏命名**：拼音缩写、谐音拆字、广告前缀（`[电影天堂www.dy2018.com]sjb爸爸`、`xd联盟`、`奇yi博士`、`大丨风杀`）。
2. **年份与数字误判**：片名自带数字被误当上映年（`神奇女侠1984` → 错标 `(1984)`）；剧集按分季年而非首播年搜索（`鱿鱼游戏 第三季` 应锚定首播年 `2021` + `Season 3`）。
3. **单信号误刮与花絮串台**：只看文件名不看体积/时长/父目录，导致 40.6 GB《奥本海默》被错刮为 `O (2023)`、17.5 GB 4K《蜘蛛侠》被错刮为 Fan's Guide、15 MB 花絮被错刮成漫威/怪奇物语正片电影。
4. **重复洗版与字幕丢失**：同一部电影同时存在 2160p MKV 与 720p RMVB，或重命名视频时把旧目录下的 `.ass`/`.srt` 外挂字幕遗弃。
5. **用户心理恐惧**：不敢点击“自动整理”，担心误删几 TB 珍贵数据且无法后悔。

**Phase 1 MVP 目标**：打造一款**内存 `< 50 MB`、零直接删除、支持一键回滚**的 Go 单容器 Docker 工具，先把 **影视库 AI 语义重命名 + 外挂字幕抢救 + 画质择优去重** 做到极致，为 **CinePort 影港** 提供 100% 标准化的片库输入。

---

## 2. 平台与分发路线图

| 阶段 | 交付物 | 目标平台 | 核心范围 |
|---|---|---|---|
| **Phase 1（MVP，2~3 周）** | 单容器 Docker 镜像（`amd64` + `arm64`） | 飞牛 fnOS / 群晖 DSM / 威联通 QNAP 通用 | 影视库扫描、5 步 AI 语义识别 + 硬门控校验、外挂字幕抢救、画质择优去重、Dry-Run 预览、隔离区、一键 Undo |
| **Phase 2（上架冷启动）** | 原生 `.fpk` 安装包 + 社区源 | **飞牛 fnOS 应用中心首发** + 威联通 MyQNAP | 原生桌面图标入口、定时巡检任务、CinePort 联动引导、BYOK / 托管额度切换 |
| **Phase 3（通用管家）** | 通用目录 AI 整理模块 | 飞牛 / 威联通 / 群晖全平台 | 支持下载目录、工作目录按业务/类型自动归类并生成 `README.md` 索引 |

---

## 3. 核心功能规格（Phase 1 MVP）

### 3.1 扫描与安全过滤引擎（Scanner）
- 递归扫描用户指定的挂载根目录（如 `/media/Movie`、`/media/电视剧`）。
- **自动忽略**：`@eaDir`、`#recycle`、`.DS_Store`、`Thumbs.db`、`_待清理_隔离区`、未完成下载（`*.downloading`、`*.!qB`、`*.part`、`*.baiduyun.p.downloading`）。
- **多信号采集**：为每个视频文件提取完整上下文结构体：
  - `rel_path`、`filename`、`parent_dir`、`ext`、`file_size_bytes`、`inode`、`nlink`（检测 PT 硬链接）
  - `sibling_subtitles`（同目录外挂字幕列表）
  - `episode_count_in_dir`（同目录视频数，用于区分 7 集迷你剧 vs 56 集长剧）
  - 可选媒体探测信息：`duration_sec`、`resolution`（通过内置轻量 MP4/MKV header 解析，无需重型 ffmpeg 依赖，或可选挂载 ffprobe）。

### 3.2 五步 AI 语义识别与硬门控管线（AI Parser + Verification Gate）

1. **Step 1：确定性预清洗（Pre-Clean）**
   - 剥离已知资源站广告前缀/域名与编码噪声；提取分辨率（`2160p/1080p/720p/480p`）、分段标记（`-cd1/-cd2`）、季集号（`S01E01`/`第01集`/`EP00`）、花絮关键词（`花絮/幕后/Trailer/Sample`）。
2. **Step 2：多信号联合 AI 解析（支持 OpenAI 兼容协议 / BYOK / `new-api`）**
   - 批量打包（如每批 10~20 条）将 `{filename, parent_dir, sibling_subtitles, file_size_mb, duration_min, episode_count_in_dir}` 喂给 LLM。
   - 强制输出结构化 JSON：
     ```json
     {
       "canonical_zh": "摔跤吧！爸爸",
       "canonical_orig": "Dangal",
       "release_year": 2016,
       "media_type": "movie",
       "season": null,
       "episode": null,
       "part": "",
       "is_extra": false,
       "confidence": 0.98,
       "reason": "还原拼音缩写 sjb爸爸 -> 摔跤吧！爸爸"
     }
     ```
3. **Step 3：双库级联校验（TMDB + 豆瓣）**
   - 优先 `TMDB(canonical_orig + release_year)` → `TMDB(canonical_zh + release_year)` → 豆瓣/TMDB 宽搜 Top-5 重排。
4. **Step 4：3 条硬门控校验（防误刮核心）**
   - **时长/体积门控**：`file_size < 100 MB` 或 `duration < 15 min` 禁止匹配长片正片（自动降级为 `extra` 或标记需人工确认）；`file_size > 1.5 GB` 禁止匹配 `Making of / Fan's Guide / Featurette` 短片。
   - **年代合理性校验**：文件含 `2160p / HDR / WEB-DL / Atmos` 且无明确年份时，加权近 10 年条目，防止 2021 新片被误配为 1987 同名老片。
   - **剧集集数匹配度校验**：同目录有 `N` 集时，优先匹配总集数 `>= N` 且最接近的剧集版本（如 7 集《伊甸园之东》精准命中 2026 美剧而非 2008 56 集韩剧）。
5. **Step 5：标准命名生成**
   - **电影**：`Movie/<标准中文片名> (<上映年份>)/<标准中文片名> (<上映年份>) [分辨率][分段].ext`
   - **电视剧**：`电视剧/<标准中文剧名> (<首播年份>)/Season <N>/<标准中文剧名> - S<XX>E<YY>.ext`（花絮入 `Extras/`，特别篇入 `Specials/`）

### 3.3 外挂字幕自动跟随与抢救（Subtitle Rescue）
- 视频移动/重命名时，同目录所有匹配外挂字幕（`.srt/.ass/.ssa/.sub/.idx/.vtt/.sup`）自动同步改名跟随。
- 扫描“无视频残余旧目录”中的孤立字幕，若能与现有标准电影匹配，自动生成 `RESCUE_SUB` 计划归位至对应电影目录。

### 3.4 画质择优去重引擎（Quality Deduplicator）
- 以 `(media_type, tmdb_id)`（或标准化 `片名 (年份)`）分组检测多版本重复：
  - **自动排除非重复**：`-cd1/-cd2` 分段影片、不同年份的翻拍/续集（如 `美女与野兽 (1991)` vs `美女与野兽 (2017)`）。
  - **综合画质评分**：`分辨率权重 (2160p=400, 1080p=300, 720p=200, 480p=100)` + `封装权重 (MKV/MP4=50, AVI=20, RMVB=0)` + `码率/体积分`。
  - 默认建议保留最高分版本，低画质版本生成 `QUARANTINE` 计划移入隔离区，并统计预计释放空间（GB）。

### 3.5 Dry-Run 预览、隔离区与一键回滚（Undo）
- **Plan Preview UI**：表格展示每条操作类型（`RENAME` / `MOVE` / `RESCUE_SUB` / `QUARANTINE`）、原路径、目标路径、置信度、预计释放空间，支持用户取消勾选任意单条。
- **隔离区管理**：所有被替换的重复文件与空残余目录移至 `<MediaRoot>/_待清理_隔离区/<JobID>/`，支持在 Web UI 随时查看或手动二次确认清空。
- **一键回滚**：按 `operations` 表逆序执行还原，还原前校验目标位置是否被新文件占用，确保零覆盖。

---

## 4. 技术架构

```text
+---------------------------------------------------------------+
|  Single Docker Container (< 30 MB image, < 50 MB RAM)         |
|                                                               |
|  [Embedded SPA Web UI]  <-- REST API / SSE -->  [Go Backend]  |
|   (Vite + Preact/Vue)                           (net/http)    |
|                                                     |         |
|   +------------------+  +-------------------+  +----+------+  |
|   | Scanner & Header |  | AI Parser + Gate  |  | Tx Engine |  |
|   | (Pure Go)        |  | (OpenAI API/TMDB) |  | (Undo/Mv) |  |
|   +------------------+  +-------------------+  +----+------+  |
|                                                     |         |
|                              [Pure Go SQLite: modernc.org]    |
+---------------------------------------------------------------+
             |                                      |
      /data (SQLite & cfg)                /media (NAS Volume)
```

---

## 5. SQLite 数据库 Schema

```sql
-- 1. 系统配置（API Key 加密存储，支持 BYOK / new-api）
CREATE TABLE settings (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- 2. 整理任务（每次 Dry-Run 生成一条 Job）
CREATE TABLE jobs (
    id                 TEXT PRIMARY KEY,          -- UUID / timestamp id
    kind               TEXT NOT NULL,             -- 'organize_media' | 'dedupe_media'
    root_path          TEXT NOT NULL,
    status             TEXT NOT NULL,             -- 'PLANNED' | 'APPLYING' | 'APPLIED' | 'PARTIAL' | 'ROLLED_BACK'
    total_ops          INTEGER DEFAULT 0,
    applied_ops        INTEGER DEFAULT 0,
    estimated_free_mb  REAL DEFAULT 0,
    created_at         DATETIME DEFAULT CURRENT_TIMESTAMP,
    applied_at         DATETIME,
    rolled_back_at     DATETIME
);

-- 3. 原子操作事务日志（核心：驱动预览、执行与一键 Undo）
CREATE TABLE operations (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    job_id       TEXT NOT NULL REFERENCES jobs(id),
    seq          INTEGER NOT NULL,                -- 执行顺序，Undo 按 seq DESC 逆序
    op_type      TEXT NOT NULL,                   -- 'RENAME_VID' | 'RESCUE_SUB' | 'QUARANTINE_DUPE' | 'QUARANTINE_DIR'
    src_path     TEXT NOT NULL,
    dst_path     TEXT NOT NULL,
    file_size    INTEGER DEFAULT 0,
    nlink        INTEGER DEFAULT 1,
    confidence   REAL DEFAULT 1.0,
    reason       TEXT DEFAULT '',
    selected     INTEGER DEFAULT 1,               -- 用户预览时可勾选/取消
    status       TEXT NOT NULL DEFAULT 'PENDING', -- 'PENDING' | 'APPLIED' | 'FAILED' | 'SKIPPED' | 'UNDONE'
    error_msg    TEXT DEFAULT '',
    executed_at  DATETIME
);
CREATE INDEX idx_operations_job_seq ON operations(job_id, seq);

-- 4. 媒体识别缓存（避免重复消耗 AI Token 与 TMDB 配额）
CREATE TABLE media_cache (
    fingerprint     TEXT PRIMARY KEY,             -- hash(parent_dir + filename + size)
    canonical_zh    TEXT NOT NULL,
    canonical_orig  TEXT DEFAULT '',
    release_year    INTEGER,
    media_type      TEXT NOT NULL,                -- 'movie' | 'tv' | 'extra'
    tmdb_id         INTEGER,
    douban_id       TEXT DEFAULT '',
    season          INTEGER,
    episode         INTEGER,
    confidence      REAL DEFAULT 0,
    raw_json        TEXT NOT NULL,
    updated_at      DATETIME DEFAULT CURRENT_TIMESTAMP
);
```

---

## 6. REST API 接口规范（v1）

| 方法 | 路径 | 说明 |
|---|---|---|
| `GET` | `/api/v1/health` | 健康检查、版本、内存占用、挂载目录可写性检测 |
| `GET/PUT` | `/api/v1/settings` | 读取/保存 LLM BaseURL/Model/API Key（脱敏返回）、TMDB Key、媒体路径 |
| `POST` | `/api/v1/jobs/plan` | 发起扫描 + AI 识别 + 去重分析，生成 Dry-Run `job_id`（SSE 推送进度） |
| `GET` | `/api/v1/jobs` | 获取历史任务列表与状态 |
| `GET` | `/api/v1/jobs/:id` | 获取指定 Job 详情与完整 `operations` 预览清单 |
| `PATCH` | `/api/v1/jobs/:id/operations` | 批量更新用户勾选状态（`selected`）或手动修正目标路径 |
| `POST` | `/api/v1/jobs/:id/apply` | 按 `seq ASC` 事务化执行已勾选操作（仅允许 `PLANNED` 状态） |
| `POST` | `/api/v1/jobs/:id/undo` | 按 `seq DESC` 一键回滚已执行操作 |
| `GET` | `/api/v1/quarantine` | 查看 `_待清理_隔离区` 各批次占用空间与文件列表 |
| `DELETE` | `/api/v1/quarantine/:job_id` | 用户二次确认后手动清空指定批次隔离区释放磁盘空间 |

---

## 7. Docker Compose 部署模板

仓库根目录已提供标准 [docker-compose.yml](file:///Users/weiwu/projects/nas-organizer/docker-compose.yml)，适配飞牛 fnOS / 群晖 Container Manager / 威联通 Container Station：
- 端口：`18900:8080`
- 资源上限：`mem_limit: 128m`、`cpus: 1.0`
- 卷挂载：`/data`（SQLite 配置与回滚库）、`/media`（同卷挂载确保 `rename(2)` 毫秒级原子移动且不破坏硬链接）

---

## 8. 黄金回归测试样本集（MVP 验收必过）

以下真实样本必须在 `go test ./...` 中 100% 准确解析并通过门控校验：
1. `[电影天堂www.dy2018.com]sjb爸爸BD中字.rmvb` → `摔跤吧！爸爸 (2016)`
2. `[电影天堂www.dy2018.com]xd联盟HD高清国粤双语中字.mkv` → `侠盗联盟 (2017)`
3. `大丨风杀/1080P.mp4` → `大风杀 (2025)`
4. `神奇女侠1984 (1984)/神奇女侠1984 (1984) 1080p.mkv` → `神奇女侠1984 (2020)`
5. `奥本海默 (2023) 1080P` + `O.2023.BluRay.1080p.REMUX.mkv` (40.6 GB) → `奥本海默 (2023)`
6. `A Fan's Guide to Spider-Man Homecoming (2017) 2160p.mkv` (17.5 GB) → 门控拦截 Fan's Guide，修正为 `蜘蛛侠：英雄归来 (2017)`
7. `S-三大队2023/花絮2.mp4` (15.9 MB) → 门控识别为 `extra`，禁止误刮为电影
8. `伊甸园之东/01.mp4..07.mp4`（7 集）→ `伊甸园之东 (2026)/Season 1/伊甸园之东 - S01E01..07.mp4`
9. `鱿鱼游戏 第三季/鱿鱼游戏第三季01.mp4` → `鱿鱼游戏 (2021)/Season 3/鱿鱼游戏 - S03E01.mp4`
10. `感谢你抽烟1.rmvb` + `感谢你抽烟2.rmvb` → 识别为分段 `-cd1/-cd2`，**不判定为重复**
11. `美女与野兽 (1991)` + `美女与野兽 (2017)` → 识别为不同年份影片，**不判定为重复**
12. `黑寡妇 (1987) 720p.mp4` (2.8 GB) + `黑寡妇 (2021) 2160p.mkv` (23.5 GB) → 保留 2160p，720p 移入隔离区
