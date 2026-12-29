# AGENTS.md — TidyPort · 静港（NAS AI 智能文件与影视整理管家）

本文件定义了本仓库（`/Users/weiwu/projects/tidyport`）所有 AI Agent（本地与云端 Remote Agent）必须严格遵守的工程规范与安全红线。

---

## 1. 产品定位与工程铁律

- **正式品牌**：**TidyPort · 静港**（仓库与镜像标识：`tidyport`），与公司 `HomePort`、`CinePort · 影港` 共同组成苏州澹宸「Port 家庭数字铁三角」。
- **产品定位**：面向飞牛 fnOS / 群晖 DSM / 威联通 QNAP 等 NAS 平台的轻量级 **AI 智能文件与影视整理管家**。
- **极致轻量（适配低功耗 NAS）**：
  - 后端使用 **Go 单二进制**（纯 Go / 无重型 CGO 或 Python 依赖，SQLite 优先采用 `modernc.org/sqlite` 纯 Go 驱动），运行时常驻内存目标 **`< 50 MB`**，兼容双核 J3355 / N100 / ARM64 NAS。
  - 前端使用轻量静态 SPA，通过 `go:embed` 直接打入单一二进制，整包 Docker 镜像目标 **`< 30 MB`**。

---

## 2. 文件操作安全红线（绝对不可违背）

1. **Dry-Run 先行**：任何重命名、移动、去重、归档操作都必须先生成结构化 **Plan（Dry-Run 预览清单）**，经用户明确确认后才允许进入 `Apply` 执行阶段。
2. **零直接删除原则**：
   - 严禁在整理流程中直接 `os.Remove` / `os.RemoveAll` 删除用户的视频、字幕、文档等业务文件。
   - 所有重复文件、低画质版本、残余空目录必须先移动至隔离区目录（默认 `<MediaRoot>/_待清理_隔离区/<JobID>/`），仅允许用户在隔离区界面二次确认后手动清空。
3. **SQLite 事务日志 + 一键回滚（Undo）**：
   - 每一次文件系统移动/重命名操作，在执行前写入 `operations` 表（状态 `PENDING`），执行成功后更新为 `APPLIED`（失败记 `FAILED` + 错误原因）。
   - 必须保证任意已执行的 Job 都支持逆序 **一键 Undo**，将文件与字幕完整还原至原路径（若目标原路径被占用则中止并告警，绝不静默覆盖）。
4. **防覆盖与防误伤保护**：
   - 目标路径已存在时，严禁静默覆盖，必须自动追加版本后缀或报错阻断。
   - **PT 硬链接保护**：检测 `stat.Nlink > 1`（硬链接文件）时，默认提示或仅在同卷内安全重命名，严禁跨卷拷贝/破坏保种。
   - **系统与下载保护**：自动忽略 `@eaDir`、`#recycle`、`.DS_Store`、`Thumbs.db`、`.downloading`、`.!qB`、`.part`、`*.baiduyun.p.downloading` 等系统与未完成下载文件。
   - **外挂字幕跟随**：移动或重命名视频文件时，必须同步发现并跟随重命名同目录关联的外挂字幕（`.srt`、`.ass`、`.ssa`、`.sub`、`.idx`、`.vtt`、`.sup`）。

---

## 3. 安全与凭证管理

- **绝不硬编码任何 API Key / Token / 密码**（包括 LLM API Key、TMDB API Key、豆瓣 Cookie、NAS 密码）。
- 所有敏感配置通过环境变量（`.env` / Docker Env）或 Web UI 配置并加密存储在本地 SQLite/配置文件中；云端运行时使用 **Network secrets**。
- `.env`、`*.db`、`*.sqlite*` 必须列入 `.gitignore`，严禁提交至 Git 仓库。

---

## 4. 代码与协作规范

- 跨本地 / 云端交接一律走 Git 分支与 PR，任务告一段落后及时 `commit & push`。
- 核心模块（片名清洗、AI 响应校验门控、去重评分器、事务回滚引擎）必须具备高覆盖率 Go 单元测试（`go test ./...`），并用真实脏数据样本（如 `sjb爸爸`、`神奇女侠1984`、`O.2023`、`伊甸园之东 7集`、`-cd1/-cd2`）作为回归测试用例。
