# 飞牛 fnOS 官方社区 & 什么值得买（SMZDM）首发图文

## 标题
**仅占 2MB 内存！飞牛/群晖 NAS 神器 TidyPort 静港：一键用 AI 洗净杂乱影视库，释放 64GB 空间还能一键反悔**

---

## 正文结构（配 3 张实测图）

### 痛点：网盘转存/早年下载的片库，刮削器根本认不出来！
玩 NAS 最头疼的事之一，就是早年从电影天堂、百度网盘、迅雷攒下来的几百部电影：
- 名字带一堆广告前缀、拼音缩写（`sjb爸爸`、`xd联盟`、`大丨风杀`）
- 同一部电影同时存着 4K MKV 和早年的 1GB RMVB，白白浪费几十 G 空间
- 剧集和电影混在一个文件夹里，海报墙刮出来一堆牛头不对马嘴的封面

> **[配图 1：AI 纠偏对比图 — 左边 6 个真实翻车脏文件名 vs 右边 TidyPort 100% 精准识别]**

---

### 为什么推荐 **TidyPort · 静港**？
1. **老 NAS 也能无痛跑**：纯 Go 编写，镜像只有 **19 MB**，实测常驻内存不到 **2 MB**，完全不卡飞牛/群晖/威联通！
2. **真的懂中文资源站**：内置 5 步 AI 语义识别 + 3 条硬门控，专治国内脏命名，自动按 **豆瓣 / TMDB 最容易识别的标准**（`片名 (年份)`、`Season N / 剧名 - S01E01`）重命名，配合 **飞牛影视 / CinePort 影港 / Infuse / Emby** 刮削命中率直接拉满。
3. **自动帮你清重复、抢救字幕**：自动对比 `4K > 1080p > 720p`、`MKV/MP4 > RMVB`，只留画质最好的一个版本；顺手把以前散落在旧文件夹里的 `.ass`/`.srt` 外挂字幕全部抢救归位。
4. **最关键：绝不误删，支持一键反悔（Undo）**：
   - 先 **Dry-Run 预览**，哪条不想改直接取消勾选；
   - 低画质重复片**不会直接删除**，而是移进 `_待清理_隔离区`，确认没问题再手动清空；
   - 任何时候点一下 **「一键回滚」**，秒级还原回整理前的样子！

> **[配图 2：群晖 DS218+ 实测 `1.72 MiB` 内存截图 + Web UI 体检战报卡片]**

---

### 30 秒保姆级部署教程（飞牛 fnOS / 群晖 / 威联通通用）

#### 方法一：SSH 一键脚本（国内高速源）
```bash
curl -fsSL https://www.szdanchen.cn/dl/tidyport/install.sh | bash
```

#### 方法二：飞牛 / 群晖 Docker Compose 直接粘贴
```yaml
services:
  tidyport:
    image: ghcr.io/williswu/tidyport:latest
    container_name: tidyport
    restart: unless-stopped
    ports:
      - "18900:8080"
    environment:
      - TZ=Asia/Shanghai
      - TIDYPORT_DATA_DIR=/data
      - TIDYPORT_MEDIA_DIR=/media
    volumes:
      - ./data:/data
      - /你的影视目录:/media
    mem_limit: 128m
```

部署完成后打开浏览器访问 `http://你的NAS内网IP:18900`：
1. 在「AI 与设置」填入你的 OpenAI 兼容 Key（支持 DeepSeek / Gemini / 自建 new-api，不填也能用内置规则先体检）；
2. 点击 **「开始 Dry-Run 扫描」** 查看完整预览清单与预计释放空间；
3. 确认无误点执行，整理完还可以一键导出你的 **NAS 体检战报图**！

> **[配图 3：Dry-Run 预览与一键回滚操作界面截图]**

*（飞牛原生 `.fpk` 应用商店版本正在适配打包中，欢迎评论区催更和反馈你遇到的奇葩文件名！）*
