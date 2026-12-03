# 新整理与归档中心（Ark Archiver）权威架构与接口契约

> **状态**：V1.6 增量契约定稿（经开弓确认，作为 美工 / 高级牛马hydro / 铁面无私质检员 唯一权威契约）
> **最后更新**：2026-12-03（V1.6）

---

## 1. 核心约束与已拍板默认值

| 维度 | 最终定稿规范 |
|---|---|
| **Ark 后端零侵入（V1.1 修订）** | 严禁修改 `cmd/ark/*`、`internal/api/*`、`internal/pipeline/*`、`internal/store/*`、`internal/p115/*`、`web/embed.go` 任何 Go 代码，严格保留 Ark 后端 `/api/v1/organizer/*` 联动接口。V1.1 仅允许调整 `web/dist/*` 移除 6656 旧「目录整理」UI 视图并提供直达 `:6657` 的跳转入口。新服务代码全部落在 `cmd/archiver/`、`internal/archiver/`、`web_archiver/` 及部署文件。 |
| **运行形态与端口** | 同容器旁路独立 Go 静态二进制 `/usr/local/bin/ark-archiver`；Ark 主程序监听 `:6656`，新服务监听 `:6657`；独立 SQLite 库 `/config/archiver.db`（WAL 模式）。 |
| **容器内存预算** | `deploy/compose.ugreen.yaml` 中 `mem_limit` 调整为 `320m`；Ark 限 `GOMEMLIMIT=48MiB`，旁路限 `ARCHIVER_MEM_LIMIT_MB=32`（`GOMEMLIMIT=32MiB`、`GOGC=50`）。 |
| **前端零构建嵌入** | 沿用 `web/` 模式：新增 `web_archiver/embed.go`（`package webarchiver`，`//go:embed dist/*`，导出 `DistFS() fs.FS`），前端纯原生 HTML/CSS/JS 输出至 `web_archiver/dist/`（`index.html`、`app.css`、`app.js`），复用 `design-system/ark/MASTER.md` 与 `tokens.css` 深色仪表盘规范，零 Node 构建链。 |
| **默认落点策略** | ① 确认垃圾（广告导航文件、黑名单 SHA1、广告关键词小文件、拆壳后残留空外壳）→ 默认 `action_type="trash"`（**直删 115 回收站**）；<br>② 2020 年前旧资源 & SHA1 重复文件/重复合集 → 默认 `action_type="delete"`（先归 `待删除/` 目录，界面支持一键单条/批量改标 `trash` 直删回收站）。 |
| **鉴权方式** | 默认局域网免登录（`ARCHIVER_NO_AUTH=true`）；若设置了 `ARCHIVER_ACCESS_TOKEN` 或 `ARCHIVER_NO_AUTH=false`，则所有 `/api/v1/*` 要求 `Authorization: Bearer <token>`（`/health/live`、`/health/ready`、静态页面与 `/api/v1/status` 免鉴权或返回 `auth_required: true` 触发前端弹窗输入 Token 存 `localStorage`）。同源写保护：无 Bearer 头的跨站 `POST/PUT/PATCH/DELETE` 返回 `403 CROSS_ORIGIN_FORBIDDEN`。 |
| **定时归档默认值** | 默认关闭（需用户选定目标 CID 后手动开启）；新建定时任务默认模板：Cron `30 3 * * *`（每天 03:30）、`policy="auto_safe_only"`、`max_auto_items=2000`、`pause_ark_scheduler=false`。定时任务绝不自动执行 `review_required=true` 的条目，也不自动执行低/中置信度 `trash`。 |
| **明确排除范围** | 不包含本地 0KB 预览目录树反向同步；不包含本地视频抽帧 OCR。 |

---

## 2. 容器与端口部署规范

### 2.1 `Dockerfile`
- Builder 阶段并行编译第二个静态二进制：
  ```dockerfile
  RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
      go build -trimpath -ldflags="-s -w" \
      -o /out/ark-archiver ./cmd/archiver
  ```
- Runtime 阶段拷贝 `/out/ark-archiver` 到 `/usr/local/bin/ark-archiver`，设置 `EXPOSE 6656 6657`。
- `HEALTHCHECK` 保持检查 `/usr/local/bin/ark --healthcheck`（旁路故障绝不影响 Ark 容器健康状态）。

### 2.2 `scripts/docker-entrypoint.sh`
- 环境变量默认值：
  - `ARCHIVER_ENABLED="${ARCHIVER_ENABLED:-true}"`
  - `ARCHIVER_LISTEN_ADDR="${ARCHIVER_LISTEN_ADDR:-:6657}"`
  - 若 `ARCHIVER_ARK_BASE_URL` 未设置，自动从 `ARK_LISTEN_ADDR` 提取端口号（默认 `:5656`，compose 中设为 `:6656`），拼出 `http://127.0.0.1:<port>`。
  - `ARCHIVER_DATA_DIR="${ARCHIVER_DATA_DIR:-$DATA_DIR}"`
- 当 `ARCHIVER_ENABLED=true` 时，以与 Ark 相同的 `PUID/PGID` 权限在后台启动 `ark-archiver`（单独设置 `GOMEMLIMIT="${ARCHIVER_MEM_LIMIT_MB:-32}MiB"`）；主进程运行 `ark`；trap `SIGTERM/SIGINT` 转发给两个子进程实现优雅退出；若 `ark-archiver` 意外退出，**不终止 `ark`**。

### 2.3 `deploy/compose.ugreen.yaml`
```yaml
environment:
  ARK_LISTEN_ADDR: ":6656"
  ARCHIVER_ENABLED: "true"
  ARCHIVER_LISTEN_ADDR: ":6657"
  ARCHIVER_ARK_BASE_URL: "http://127.0.0.1:6656"
  ARCHIVER_ARK_TOKEN: ""          # Ark 开启鉴权时填 admin token，免鉴权留空
  ARCHIVER_ACCESS_TOKEN: ""       # 旁路自身访问令牌，留空则局域网免登录
  ARCHIVER_DATA_DIR: "/config"
  ARCHIVER_MEM_LIMIT_MB: "32"
ports:
  - "6656:6656"
  - "6657:6657"
mem_reservation: 64m
mem_limit: 320m
```

---

## 3. 与 Ark 主程序 6 项深度联动与回收站直删规范

1. **只读复用 Ark 115 凭证（零写入 `ark.db`）**：
   - `internal/archiver` 直接 import `github.com/zaiwuli/Ark/internal/p115` 与 `github.com/zaiwuli/Ark/internal/store`（只读复用，不改源码）。
   - 使用只读 DSN `file:<data_dir>/ark.db?mode=ro&_busy_timeout=5000` 读取 `settings` 表 `key='p115.config'` 及 `updated_at`，配合 `<data_dir>/secret.key`（或 `ARK_SECRET_KEY`）通过 `store.NewSealer` 解密 115 Cookie。每次执行前比对 `updated_at` 实现热刷新。
2. **确认垃圾直删 115 回收站（`action_type="trash"`）**：
   - 调用复用自 `internal/p115` 的 `(*Client).BatchDelete(ctx, sourceCID, fids)`（底层 `POST https://webapi.115.com/rb/delete`，`ignore_warn=1`，50 FID/请求，含 `990009` 重试）。
   - 旁路独立 `p115.Governor` 设保守限额（默认 `600 次/小时`、最小间隔 `1.5s`、每 1,500 条休眠 30 秒）。
   - `trash` 不可通过 `exec-csv/rollback` 回滚（`rollbackable=false`），记录独立落入 `run_trash_audit` 表，绝不混入 `run_undo_batches`。
3. **复用 Ark 广告 SHA1 黑名单 & 删后回写**：
   - 扫描生成方案前：调 `GET /api/v1/organizer/workbench` 读取 `junk_sha1_blacklist` 合并入垃圾判定。
   - `trash` 成功后（当 `sync_junk_sha1=true` 且文件 `size_bytes > 0`、`sha1 != ""` 且属于广告/垃圾规则命中）：调 `POST /api/v1/organizer/workbench/blacklist-sha1` 回写 Ark。
4. **活跃流水线防冲突护栏（`ark_locked`）**：
   - 扫描及执行前：调 `GET /api/v1/pipelines`（过滤非终态任务）与 `GET /api/v1/settings/p115`（获取托管目录 CID），提取活跃日期目录及 CID。
   - 命中活跃护栏的条目置 `ark_locked=true`、`decision_status="skipped"`，禁止自动或人工提交执行。
5. **风控熔断检查、单任务互斥与四段式执行**：
   - 启动扫描或执行前：查 `GET /api/v1/organizer/center/state`（非 `running`，遇忙返回 `409 ARK_ORGANIZE_BUSY`）和 `GET /api/v1/settings/p115`（`enabled=true` 且 `governor.circuit_open=false`，熔断时返回 `409 ARK_P115_CIRCUIT_OPEN`）。
   - 扫描导出快照（`GET /api/v1/organizer/center/snapshot/export?format=json`）后立即持久化入 `archiver.db`（绕开 Ark 30 分钟 TTL）；若为临时目标 `tmp_<CID>`（`depth=10`），导出后 `defer DELETE /api/v1/organizer/targets/{id}` 清理。
   - **严格四段式执行顺序**（每条均带 `fid` + `src_cid`）：
     - **Phase 0**：`trash`（调用 `p115.BatchDelete` 进 115 回收站，受 `confirm_trash: true` 门禁保护）；
     - **Phase 1**：`cleanup` & `delete`（隔离移动至 `待清理/` 或 `待删除/`，走 Ark `exec-csv`）；
     - **Phase 2**：`folder_move`（合集整夹移动与目录改名，按源路径深度由深到浅排序，走 Ark `exec-csv`）；
     - **Phase 3**：`file_move`（单视频拆壳提级、零散单文件归档、合集内文件改名，走 Ark `exec-csv`）。
   - Ark `exec-csv` 阶段均**先跑 `dry_run: true`**（失败则阻断真实执行），通过后再按 `batch_size`（默认 1,500）与 `batch_interval_sec`（默认 30s）分批提交 `dry_run: false`，每批完毕立即拉取 `GET /api/v1/organizer/center/exec-csv/undo-log` 存档到 `run_undo_batches`。
6. **执行后强制刷新 Ark 内存快照 & 可选调度器暂停**：
   - 全部批次完毕且 `refresh_ark_snapshot=true` 时，延迟 2 秒调用 `POST /api/v1/organizer/center/scan`（`force_refresh: true`，所有内置工具开关为 `false`）促使 Ark 更新内存快照，消除 6656 视图脱节。
   - 若定时任务开启 `pause_ark_scheduler=true` 且原 `scheduler_paused=false`，执行前调 `POST /api/v1/scheduler/pause`，`defer` 必调 `POST /api/v1/scheduler/resume`。

---

## 4. 内置规则引擎规范

### 4.1 分类判定优先级（从高到低）
1. **确认垃圾（`待清理` → 默认动作 `trash` 直删 115 回收站）**：
   - 命中 Ark/本地 SHA1 黑名单；
   - 广告/导航扩展名（默认 `.html,.htm,.txt,.xlsx,.url,.apk,.nfo,.lnk`）；
   - 命中广告关键词且小于阈值（默认 `20MB`）的文件，或指定目录下 `< small_video_mb`（默认 `100MB`，可配）的低质小视频；
   - 拆壳提级后残留的空外壳文件夹。
2. **查重 & 2020 年前旧资源（`待删除` → 默认动作 `delete` 移入 `待删除/`）**：
   - **2020 年以前资源（提取年份 `< delete_before_year`，默认 `2020`）**：直接归入 `待删除/2020年前旧资源/`（**绝不放 `待清理`**）；
   - **SHA1 重复单文件**：每组按 `dedup_keep_policy`（默认 `cleanest`）保留 1 份，其余进 `待删除/重复文件/`；
   - **重复合集**：同媒体文件 SHA1 多重集完全一致的合集保留 1 份，其余进 `待删除/重复合集/`。
3. **大神约拍与私拍泄密（优先于酒店偷拍）**：
   - 优先匹配可配置作者/主题词库（默认：`唐伯虎`、`鱼哥`、`山鸡岁月`、`韦小宝`、`SIMAGE`、`私拍泄密`、`探花约拍`、`其他自拍与人设`），归入 `大神约拍与私拍泄密/<子目录>/`，不按年月拆分。
   - 即使标题含“酒店”二字，只要命中作者/泄密关键词，仍归此处。
4. **压缩包**：
   - `.zip/.rar/.7z/.tar/.gz/.001` 等按关键词归入 `压缩包/{酒店偷拍,泄密,大神,约炮探花,其他}/`。
5. **酒店偷拍（按时间归档）**：
   - **禁止误取外层批次壳日期**（如路径段 `方舟/.../2026年/2026-11/2026-11-21`、`YYYY-MM-DD` 顶层解压日期壳）。
   - 日期提取优先级：合集/文件名自身 → 合集内子文件名。
   - **同合集跨月不拆散**：按「合集名年月 > 子文件众数年月 > 子文件最早年月」确定唯一目标月份，整夹归入 `酒店偷拍/YYYY年/YYYY-MM/`；仅有年份无月份归 `酒店偷拍/YYYY年/未标注月份/`（`YYYY年/` 下不散落单文件）。
   - **未标注日期三分类**（全部 `review_required=true`）：
     - `酒店偷拍/未标注日期/未标注年份_有文字描述/`（`review_reason="undated_desc"`：有月日或有中文描述但无年份）；
     - `酒店偷拍/未标注日期/未标注日期_批次合集/`（`review_reason="undated_batch"`：命中同批次前缀或标题聚类成组但无日期）；
     - `酒店偷拍/未标注日期/纯序号无批次/`（`review_reason="undated_seq"`：纯数字/无意义短名且无法成批）。
6. **过渡待定**：
   - 模糊短名、多规则冲突、无法清晰归类 → `过渡待定/`（`review_required=true`）。

### 4.2 合集边界、拆壳提级与聚合
- **整夹移动（`folder_move`）**：含 ≥2 个有效媒体文件，或含 `V/P/视频/图片` 配图的合集保持整夹不拆散，仅把夹带的广告文件标 `trash` 抽离。
- **单层冗余嵌套拍平**：合集文件夹下仅有唯一子目录且无同级媒体文件，取消中间壳将内容提级。
- **单视频独立外壳拆壳提级**：文件夹内去除广告/导航文件后**仅剩 1 个视频且无其他图片/音频** → 视频直接 `file_move` 提级至目标分类目录并规范命名（如原文件为无意义名则继承清洗后的外壳目录名）；夹带广告与空外壳标 `trash`。
- **同系列/同批次聚合**：同目录散落文件匹配批次前缀（`5_<8位ID>*`、`<长数字ID>_*`、`IMG_*`、`mp4_*`、`V*`、`001~099`）或去前缀后核心标题高度重合（前缀重合/相似度达阈值）时聚合入同一合集目录。

### 4.3 命名清洗规范
1. 去除网址推广前缀（如 `www.98T.la@`、`489155.com@`、`guochan2048.com-`、`[url]...`）。
2. 去除 Emoji、装饰符与冗余前缀/标签（内置默认包含：`新片推荐`、`高质酒店偷拍`、`《监控破解》`、`《居家摄像头破解》`、`【酒店摄像头】`、`【2026酒店偷拍】`、`本月佳作`、`最新流出`、`新片速递`、`HD增强版` 等，且可在 `RuleConfig.strip_prefixes` 增删）。
3. **日期前置（无下划线，文件与文件夹均适用）**：统一格式 `YYYY-MM-DD内容`（合集缺日期但内部子文件有明确日期时，提拔前置到合集名）。
4. **重复冗余日期清洗**：保留前置 `YYYY-MM-DD`，自动清除正文中的 `【今日X-XX】`、`[今日X-XX]`、`今日X月XX日` 及重复出现的 `YYYY-MM-DD` / `YYYYMMDD` / `MM-DD`。
5. 无意义文件名（如 `267.mp4`、`IMG_5915.mp4`）有日期时直接命名 `YYYY-MM-DD.mp4`；长标题尾部抓取序号 `_1`/`(1)` 清洗，仅同目录重名冲突时追加 `_1`、`_2`。
6. 替换 Windows 非法字符 `\ / : * ? " < > |` 为空格或安全字符，保留原意不截断。

---

## 5. REST API 契约（全部端点、JSON Schema 与错误码）

### 5.1 全局约定
- Base Path：`/api/v1`（静态前端由 `/` 提供，非 `/api/` 与 `/health/` 路径回退至 `index.html`）
- Content-Type：`application/json; charset=utf-8`
- 统一错误响应：
  ```json
  {
    "error": {
      "code": "TRASH_CONFIRM_REQUIRED",
      "message": "待执行项包含直删回收站条目，必须显式传入 confirm_trash=true 二次确认"
    }
  }
  ```
- 统一分页响应：
  ```json
  {
    "items": [],
    "total": 0,
    "page": 1,
    "page_size": 50
  }
  ```

### 5.2 标准错误码表
| HTTP | `error.code` | 含义与前端处理建议 |
|---|---|---|
| 400 | `VALIDATION_ERROR` | 请求 JSON 格式非法、参数越界或路径包含 `..` |
| 401 | `LOGIN_REQUIRED` / `INVALID_TOKEN` | 需要/无效 Bearer Token，前端弹出 Token 输入框 |
| 403 | `CROSS_ORIGIN_FORBIDDEN` | 跨站写请求被拦截 |
| 404 | `NOT_FOUND` | `plan_id` / `item_id` / `run_id` / `schedule_id` 不存在 |
| 409 | `JOB_BUSY` | 旁路已有运行中的扫描/执行/回滚任务 |
| 409 | `ARK_ORGANIZE_BUSY` | Ark 主程序 6656 整理中心正在运行任务 |
| 409 | `ARK_P115_CIRCUIT_OPEN` | Ark 115 客户端已触发风控熔断或未配置 Cookie |
| 409 | `DRY_RUN_REQUIRED` | 提交 `dry_run=false` 前尚未对当前方案版本完成 0 致命错误的预演 |
| 409 | `ITEM_ARK_LOCKED` | 试图修改/执行被 Ark 活跃流水线锁定的条目 |
| 422 | `TRASH_CONFIRM_REQUIRED` | 待执行集合包含 `action_type="trash"` 且 `confirm_trash != true` |
| 502 | `ARK_UNREACHABLE` | 无法连通 `ARCHIVER_ARK_BASE_URL` |

### 5.3 完整端点清单

#### 1) 健康与系统状态
- `GET /health/live` → `200 {"status":"ok"}`
- `GET /health/ready` → `200 {"status":"ready","db_ready":true}`
- `GET /api/v1/status` → `200`
  ```json
  {
    "app": "Ark Archiver",
    "version": "1.0.0",
    "listen_addr": ":6657",
    "ark_base_url": "http://127.0.0.1:6656",
    "ark_reachable": true,
    "ark_p115_enabled": true,
    "ark_circuit_open": false,
    "ark_scheduler_paused": false,
    "ark_center_status": "idle",
    "active_run_id": "",
    "auth": {
      "no_auth_mode": true,
      "authenticated": false
    }
  }
  ```

#### 2) 获取 Ark 可选扫描目标
- `GET /api/v1/targets` → `200`
  ```json
  {
    "items": [
      {
        "target_key": "custom:ot_123",
        "name": "整理2",
        "kind": "cloud",
        "cid": "31234567890",
        "depth": 10,
        "source": "organizer_target"
      }
    ]
  }
  ```
  - `source` 枚举：`"p115_system" | "cloud_source" | "organizer_target"`。

#### 3) 触发扫描并生成方案
- `POST /api/v1/plans/scan`
  - Request：
    ```json
    {
      "name": "整理2-日常扫描",
      "target_key": "custom:ot_123",
      "target_cid": "31234567890",
      "depth": 10,
      "force_refresh": true
    }
    ```
    （`target_key` 与 `target_cid` 至少填一个；若只传 `target_cid`，后端自动创建临时目标 `tmp_<CID>` 并在导出快照后清理）
  - Response：`202 Accepted`
    ```json
    {
      "plan_id": "pln_xxx",
      "run_id": "run_xxx",
      "status": "running"
    }
    ```

#### 4) 方案列表、详情与零请求重算
- `GET /api/v1/plans?page=1&page_size=20` → `200` 分页返回 `PlanSummary[]`
- `GET /api/v1/plans/{id}` → `200` 返回 `PlanSummary`
- `POST /api/v1/plans/{id}/recompute` → `200` 返回重算后的 `PlanSummary`（基于已落盘快照，0 次 115 请求，保留人工已修改的 `approved/skipped` 决策，可选 body `{"reset_manual": false}`）
- `DELETE /api/v1/plans/{id}` → `200 {"deleted": true}`

`PlanSummary` JSON Schema：
```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "PlanSummary",
  "type": "object",
  "required": [
    "id", "name", "target_key", "root_cid", "status",
    "snapshot_file_count", "total_items", "review_pending_count",
    "ready_move_count", "ready_trash_count", "ark_locked_count",
    "category_counts", "review_reason_counts", "dry_run_passed",
    "created_at", "updated_at"
  ],
  "properties": {
    "id": { "type": "string" },
    "name": { "type": "string" },
    "target_key": { "type": "string" },
    "root_cid": { "type": "string" },
    "status": { "enum": ["scanning", "ready", "executing", "completed", "failed"] },
    "snapshot_file_count": { "type": "integer", "minimum": 0 },
    "total_items": { "type": "integer", "minimum": 0 },
    "review_pending_count": { "type": "integer", "minimum": 0 },
    "ready_move_count": { "type": "integer", "minimum": 0 },
    "ready_trash_count": { "type": "integer", "minimum": 0 },
    "skipped_count": { "type": "integer", "minimum": 0 },
    "ark_locked_count": { "type": "integer", "minimum": 0 },
    "category_counts": {
      "type": "object",
      "additionalProperties": { "type": "integer" }
    },
    "review_reason_counts": {
      "type": "object",
      "additionalProperties": { "type": "integer" }
    },
    "dry_run_passed": { "type": "boolean" },
    "last_dry_run_at": { "type": "integer" },
    "last_run_id": { "type": "string" },
    "created_at": { "type": "integer" },
    "updated_at": { "type": "integer" }
  }
}
```

#### 5) 方案条目分页查询（工作台 & 全量预览共用）
- `GET /api/v1/plans/{id}/items`
  - Query 参数：
    - `review_only`: `true | false`（默认 `false`）
    - `review_reason`: `undated_desc | undated_batch | undated_seq | pending_unclear | suspected_dup | multi_rule_conflict | pre2020_check`
    - `category`: `酒店偷拍 | 大神约拍与私拍泄密 | 压缩包 | 过渡待定 | 待清理 | 待删除`
    - `action_type`: `file_move | folder_move | trash | cleanup | delete`
    - `decision_status`: `auto_ready | pending_review | approved | skipped | executed | failed`
    - `ark_locked`: `true | false`
    - `q`: 关键词模糊搜索 `src_path` / `dst_path` / `rule_reason`
    - `page`（默认 1）、`page_size`（默认 50，最大 200）
  - Response：`200` 分页返回 `PlanItem[]`

`PlanItem` JSON Schema：
```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "PlanItem",
  "type": "object",
  "required": [
    "id", "plan_id", "action_type", "exec_phase", "category", "sub_bucket",
    "src_path", "dst_path", "suggested_dst_path", "fid", "src_cid",
    "size_bytes", "is_dir", "child_count", "confidence",
    "review_required", "review_reason", "decision_status",
    "rollbackable", "ark_locked", "rule_reason", "group_key"
  ],
  "properties": {
    "id": { "type": "string" },
    "plan_id": { "type": "string" },
    "action_type": { "enum": ["file_move", "folder_move", "trash", "cleanup", "delete"] },
    "exec_phase": { "type": "integer", "enum": [0, 1, 2, 3], "description": "0=trash, 1=cleanup/delete, 2=folder_move, 3=file_move" },
    "category": { "enum": ["酒店偷拍", "大神约拍与私拍泄密", "压缩包", "过渡待定", "待清理", "待删除"] },
    "sub_bucket": { "type": "string" },
    "src_path": { "type": "string" },
    "dst_path": { "type": "string", "description": "trash 动作时可为空字符串或原路径占位" },
    "suggested_dst_path": { "type": "string" },
    "fid": { "type": "string" },
    "src_cid": { "type": "string" },
    "sha1": { "type": "string" },
    "size_bytes": { "type": "integer", "minimum": 0 },
    "is_dir": { "type": "boolean" },
    "child_count": { "type": "integer", "minimum": 0 },
    "confidence": { "enum": ["high", "medium", "low"] },
    "review_required": { "type": "boolean" },
    "review_reason": {
      "enum": ["", "undated_desc", "undated_batch", "undated_seq", "pending_unclear", "suspected_dup", "multi_rule_conflict", "pre2020_check"]
    },
    "decision_status": {
      "enum": ["auto_ready", "pending_review", "approved", "skipped", "executed", "failed"]
    },
    "rollbackable": { "type": "boolean", "description": "trash=false，其余=true" },
    "ark_locked": { "type": "boolean", "description": "命中 Ark 活跃流水线保护时为 true" },
    "rule_reason": { "type": "string" },
    "group_key": { "type": "string", "description": "同合集或同重复组分组键" }
  }
}
```

#### 6) 单条与批量人工确认
- `PATCH /api/v1/plans/{id}/items/{item_id}` → `200 {"item": PlanItem, "plan": PlanSummary}`
- `POST /api/v1/plans/{id}/items/batch` → `200 {"updated": 12, "plan": PlanSummary}`
- `POST /api/v1/plans/{id}/preview-name` → 供前端行内改名实时清洗预览：
  - Request：`{"raw_name": "...", "year_month": "2026-10"}`
  - Response：`200 {"cleaned_name": "..."}`

`ItemDecisionRequest` JSON Schema：
```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "ItemDecisionRequest",
  "type": "object",
  "required": ["decision"],
  "properties": {
    "decision": { "enum": ["approve", "trash", "move_delete", "move_cleanup", "skip", "reset"] },
    "category": { "enum": ["", "酒店偷拍", "大神约拍与私拍泄密", "压缩包", "过渡待定", "待清理", "待删除"] },
    "year_month": { "type": "string", "pattern": "^(|\\d{4}|\\d{4}-\\d{2})$" },
    "author_or_sub": { "type": "string" },
    "custom_name": { "type": "string" },
    "custom_dst_path": { "type": "string" }
  }
}
```

`BatchDecisionRequest` JSON Schema：
```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "BatchDecisionRequest",
  "type": "object",
  "required": ["item_ids", "decision"],
  "properties": {
    "item_ids": { "type": "array", "items": { "type": "string" }, "minItems": 1, "maxItems": 1000 },
    "decision": { "enum": ["approve", "trash", "move_delete", "move_cleanup", "skip", "reset"] },
    "category": { "type": "string" },
    "year_month": { "type": "string", "pattern": "^(|\\d{4}|\\d{4}-\\d{2})$" },
    "author_or_sub": { "type": "string" }
  }
}
```
> **状态变迁说明**：任何人工修改均将 `plan.dry_run_passed` 置回 `false`；`ark_locked=true` 的条目拒绝修改（返回 `409 ITEM_ARK_LOCKED`）。

#### 7) 预演、执行、进度监控、中止、回滚与回收站审计
- `POST /api/v1/plans/{id}/execute` → `202 Accepted {"run_id": "run_xxx", "status": "running", "dry_run": true}`
- `GET /api/v1/runs?plan_id=...&page=1&page_size=20` → `200` 分页返回 `RunState[]`
- `GET /api/v1/runs/{run_id}` → `200` 返回 `RunState`
- `POST /api/v1/runs/{run_id}/cancel` → `200 {"cancelled": true}`
- `POST /api/v1/runs/{run_id}/rollback` → `202 Accepted {"run_id": "run_rb_xxx", "status": "running"}`（仅回滚 `run_undo_batches` 中 `rollbackable=true` 的移动/改名记录，绝不触碰回收站）
- `GET /api/v1/runs/{run_id}/trash-audit?format=json|csv` → 返回本次直删 115 回收站的审计明细（`format=csv` 附带 UTF-8 BOM 下载）

`ExecuteRequest` JSON Schema：
```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "ExecuteRequest",
  "type": "object",
  "required": ["dry_run"],
  "properties": {
    "dry_run": { "type": "boolean" },
    "scope": { "enum": ["all_ready", "approved_only", "selected"], "default": "all_ready" },
    "item_ids": { "type": "array", "items": { "type": "string" } },
    "confirm_trash": { "type": "boolean", "default": false, "description": "待执行集合含 trash 项且 dry_run=false 时必须为 true" },
    "refresh_ark_snapshot": { "type": "boolean", "default": true },
    "sync_junk_sha1": { "type": "boolean", "default": true },
    "batch_size": { "type": "integer", "minimum": 100, "maximum": 1500, "default": 1500 },
    "batch_interval_sec": { "type": "integer", "minimum": 5, "maximum": 120, "default": 30 }
  }
}
```

`RunState` JSON Schema：
```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "RunState",
  "type": "object",
  "required": [
    "run_id", "plan_id", "mode", "status", "phase",
    "batch_cur", "batch_total", "progress_cur", "progress_total",
    "stage_label", "summary", "logs", "started_at"
  ],
  "properties": {
    "run_id": { "type": "string" },
    "plan_id": { "type": "string" },
    "mode": { "enum": ["scan", "dry_run", "exec", "rollback"] },
    "status": { "enum": ["queued", "running", "done", "cancelled", "failed"] },
    "phase": { "type": "integer", "enum": [0, 1, 2, 3] },
    "batch_cur": { "type": "integer", "minimum": 0 },
    "batch_total": { "type": "integer", "minimum": 0 },
    "progress_cur": { "type": "integer", "minimum": 0 },
    "progress_total": { "type": "integer", "minimum": 0 },
    "stage_label": { "type": "string" },
    "summary": {
      "type": "object",
      "properties": {
        "trashed": { "type": "integer" },
        "moved": { "type": "integer" },
        "renamed": { "type": "integer" },
        "skipped": { "type": "integer" },
        "failed": { "type": "integer" },
        "rollbackable_entries": { "type": "integer" },
        "sha1_synced": { "type": "integer" },
        "ark_snapshot_refreshed": { "type": "boolean" }
      }
    },
    "logs": { "type": "array", "items": { "type": "string" } },
    "errors": { "type": "array", "items": { "type": "string" } },
    "started_at": { "type": "integer" },
    "finished_at": { "type": "integer" }
  }
}
```

`TrashAuditEntry` JSON Schema（`GET /api/v1/runs/{run_id}/trash-audit` 返回 `{"items": TrashAuditEntry[]}`）：
```json
{
  "title": "TrashAuditEntry",
  "type": "object",
  "required": ["id", "run_id", "fid", "src_cid", "name", "src_path", "size_bytes", "reason", "deleted_at"],
  "properties": {
    "id": { "type": "string" },
    "run_id": { "type": "string" },
    "fid": { "type": "string" },
    "src_cid": { "type": "string" },
    "name": { "type": "string" },
    "src_path": { "type": "string" },
    "sha1": { "type": "string" },
    "size_bytes": { "type": "integer" },
    "reason": { "type": "string" },
    "sha1_synced": { "type": "boolean" },
    "deleted_at": { "type": "integer" }
  }
}
```

#### 8) 规则词库配置
- `GET /api/v1/rules` → `200` 返回 `RuleConfig`
- `PUT /api/v1/rules` → `200` 返回保存后的 `RuleConfig`

`RuleConfig` JSON Schema：
```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "RuleConfig",
  "type": "object",
  "required": ["delete_before_year", "small_video_mb", "author_rules", "strip_prefixes", "ad_exts", "ad_keywords", "dedup_keep_policy"],
  "properties": {
    "delete_before_year": { "type": "integer", "minimum": 2000, "maximum": 2100, "default": 2020 },
    "small_video_mb": { "type": "number", "minimum": 0, "default": 100 },
    "small_video_dirs": { "type": "array", "items": { "type": "string" }, "description": "生效目录关键词，空数组表示全量按阈值检查" },
    "author_rules": {
      "type": "array",
      "items": {
        "type": "object",
        "required": ["folder", "keywords"],
        "properties": {
          "folder": { "type": "string" },
          "keywords": { "type": "array", "items": { "type": "string" } }
        }
      }
    },
    "strip_prefixes": { "type": "array", "items": { "type": "string" } },
    "ad_exts": { "type": "array", "items": { "type": "string" } },
    "ad_keywords": { "type": "array", "items": { "type": "string" } },
    "ad_keyword_max_mb": { "type": "number", "minimum": 0, "default": 20 },
    "dedup_keep_policy": { "enum": ["cleanest", "newest", "oldest"], "default": "cleanest" }
  }
}
```

#### 9) 定时归档任务
- `GET /api/v1/schedules` → `200 {"items": ScheduleConfig[]}`
- `POST /api/v1/schedules` → `201 {"item": ScheduleConfig}`
- `PUT /api/v1/schedules/{id}` → `200 {"item": ScheduleConfig}`
- `DELETE /api/v1/schedules/{id}` → `200 {"deleted": true}`
- `POST /api/v1/schedules/{id}/trigger` → `202 {"plan_id": "...", "run_id": "..."}`（手动立即触发一次）

`ScheduleConfig` JSON Schema：
```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "ScheduleConfig",
  "type": "object",
  "required": ["name", "enabled", "cron_expr", "target_cid", "depth", "policy", "max_auto_items", "pause_ark_scheduler"],
  "properties": {
    "id": { "type": "string" },
    "name": { "type": "string" },
    "enabled": { "type": "boolean", "default": false },
    "cron_expr": { "type": "string", "default": "30 3 * * *" },
    "target_key": { "type": "string" },
    "target_cid": { "type": "string" },
    "depth": { "type": "integer", "minimum": 1, "maximum": 10, "default": 10 },
    "policy": { "enum": ["plan_only", "auto_safe_only"], "default": "auto_safe_only" },
    "max_auto_items": { "type": "integer", "minimum": 1, "default": 2000 },
    "pause_ark_scheduler": { "type": "boolean", "default": false },
    "last_run_at": { "type": "integer" },
    "last_status": { "type": "string" },
    "last_plan_id": { "type": "string" },
    "last_summary": { "type": "string" },
    "next_run_at": { "type": "integer" }
  }
}
```

---

## 6. 前端 `web_archiver` 交付契约（美工）

- **文件结构**：
  - `web_archiver/embed.go`：`package webarchiver`，`//go:embed dist/*`，导出 `func DistFS() fs.FS`
  - `web_archiver/dist/index.html`、`app.css`、`app.js`（可选静态 SVG/favicon）
- **核心视图**：
  1. **顶栏与扫描启动区**：实时展示 `/api/v1/status`（Ark 6656 连通、115 熔断状态、活跃任务）、目标下拉/临时 CID 输入、深度选择与扫描进度条。
  2. **人工确认工作台**：按 `review_reason` 分 Tab + 计数徽标；`ark_locked=true` 置灰锁定并显示原因提示；对比展示 `src_path → dst_path`；支持单条/批量改分类、设年月/作者、行内改名（调用 `/preview-name` 实时清洗预览）、移入 `待删除`、一键改标 `trash`（直删 115 回收站）、跳过与重置。
  3. **方案总览与安全执行区**：6 大分类统计卡、全量预览筛选、两步执行流（先 `dry_run:true` → 解锁真实执行弹窗，拆分展示「可回滚移动/改名 X 条」与「**直入 115 回收站（不可自动回滚）Y 条**」勾选确认后传 `confirm_trash:true`）、分阶段/分批次进度与日志、中止、回滚入口及 `trash-audit` 查看与 CSV 导出。
  4. **定时归档管理页**：开关、Cron 预设/自定义（默认 `30 3 * * *`）、熔断上限（默认 `2000`）、策略（默认 `auto_safe_only`）、执行期间暂停 Ark 巡检开关、下次触发时间、手动试跑与历史状态。
  5. **规则词库页**：编辑 `RuleConfig` 并在保存后一键触发 `POST /api/v1/plans/{id}/recompute`。
- **视觉与规范**：遵循 `design-system/ark/MASTER.md`（深色底 `#0F172A`/卡片 `#1B2336`/主绿 `#22C55E`/危险红 `#EF4444`），全套 SVG 图标零 Emoji，适配 375/768/1024/1440px，支持 `prefers-reduced-motion`。

---

## 7. 独立验收标准清单（AC-01 ~ AC-27，供 铁面无私质检员 复测）

| 编号 | 验收项 | 可验证通过标准 |
|---|---|---|
| **AC-01** | **Ark 后端零侵入（V1.1 修订）** | `git diff cmd/ark internal/api internal/pipeline internal/store internal/p115 web/embed.go` 完全为空；仅 `web/dist/*` 允许移除旧目录整理 UI 与增加 `:6657` 跳转；Ark `/api/v1/organizer/*` 接口与后端 `go test` 100% 通过 |
| **AC-02** | **双端口旁路与故障隔离** | 同容器 `6656`（Ark）与 `6657`（新服务）均正常监听服务；主动 kill `ark-archiver` 不影响 `6656` 响应及容器 `HEALTHCHECK` |
| **AC-03** | **2020 年前直入待删除** | 样本 `2019-12-31` 归 `待删除/2020年前旧资源/`（`action_type="delete"`，绝不进 `待清理`）；样本 `2020-01-01` 归 `酒店偷拍/2020年/2020-01/` |
| **AC-04** | **未标注日期三分类 & 跨月不拆散** | 三类样本准确落入 `未标注年份_有文字描述`(`undated_desc`)、`未标注日期_批次合集`(`undated_batch`)、`纯序号无批次`(`undated_seq`) 且 `review_required=true`；含 `2026-09-30` 与 `2026-10-01` 的同一合集整夹归入同一月份，零拆散 |
| **AC-05** | **单视频拆壳提级 & 合集保护** | 1视频+1广告xlsx 外壳文件夹 → 视频 `file_move` 提级并规范命名、广告与空外壳标 `trash`；2视频或1视频+多图合集保持 `folder_move` 不误拆 |
| **AC-06** | **命名清洗与冗余日期去重** | `www.98T.la@高质酒店偷拍新片推荐2026-08-12【今日8-12】测试 (1).mp4` 清洗为 `2026-08-12测试.mp4`（无下划线、无重复日期、非法字符已替换、仅重名冲突时保留序号） |
| **AC-07** | **作者优先于酒店偷拍** | 含“酒店”二字且命中作者/泄密关键词（如“唐伯虎酒店约拍”）归入 `大神约拍与私拍泄密/唐伯虎/`，不误分入 `酒店偷拍` |
| **AC-08** | **人工确认闭环** | 单条/批量改分类、设年月、改名、标待删/回收站/跳过后刷新不丢失；被跳过项绝不下发给 Ark；修改后 `dry_run_passed` 重置为 `false` |
| **AC-09** | **安全执行与跨 TTL 回滚** | 强制先 `dry_run` 通过方可真执行；四阶段有序执行；>1500 条自动拆批且批间间隔生效；每条 `exec-csv` 必带 `fid`+`src_cid`；模拟 Ark 快照过期（>30m）后执行与多批回滚仍成功 |
| **AC-10** | **定时归档与熔断** | Cron 调度触发正常；`auto_safe_only` 只执行 `high` 置信度非待确认项，绝不动 `pending_review` 项；变更条数超 `max_auto_items` 时阻断自动执行并记录告警 |
| **AC-11** | **性能与资源预算** | 10,000 条快照规则计算 `< 3s`；旁路空闲 RSS `< 25MB`；前端分页筛选与批量操作流畅 |
| **AC-12** | **安全与前端规范** | 拒绝含 `..` 路径；跨站写拦截返回 `403`；配 `ARCHIVER_ACCESS_TOKEN` 时未带令牌返回 `401`；前端纯 SVG 零 Emoji、移动端 375px 无横向滚动、所有接口字段与契约 100% 匹配 |
| **AC-13** | **确认垃圾直删回收站** | 确认垃圾走 `trash` 调 `p115.BatchDelete`（Mock 校验 `/rb/delete`、50/批与节流）；含 `trash` 执行未传 `confirm_trash=true` 返回 `422 TRASH_CONFIRM_REQUIRED`；写入 `run_trash_audit`、标 `rollbackable=false` 且不污染 `run_undo_batches` |
| **AC-14** | **Ark 联动一致性** | ① 只读打开 `ark.db` 解密 Cookie（零写入、Cookie 更新热感知）；② Ark `governor.circuit_open=true` 时阻断执行；③ 活跃流水线对应日期/CID 标 `ark_locked=true` 且不可修改/执行；④ `trash` 成功后调用 Ark `blacklist-sha1` 同步；⑤ 全部批次完成后自动触发 Ark `center/scan (force_refresh=true)` 刷新快照 |
| **AC-15** | **6656 移除旧整理 UI & 6657 日夜主题** | ① `6656` 页面彻底移除旧「目录整理」视图与定时拉取，侧边栏提供直达 `:6657` 的跳转入口，原有任务/导入/来源/日志/设置无回归；② `6657` 顶栏支持 Light/Dark 即时切换并持久化至 `localStorage`，日间模式对比度 ≥ 4.5:1 无文字/控件失真 |
| **AC-16** | **分类体系动态可配置** | ① `GET/PUT /api/v1/rules` 支持动态 `categories` 增删改与持久化（老数据自动平滑迁移）；② 新增自定义分类并重算方案后，命中关键词的样本准确落入新分类目标路径；③ 前端方案总览统计卡、筛选器与单条/批量编辑下拉框全部动态渲染，零写死分类名 |
| **AC-17** | **方案总览与规则词库 UI 重构减负** | ① 「方案总览」收敛为「扫描入口 → 分类摘要 → 预演/安全执行」清晰三段式主线，高级执行参数默认折叠，全量预览表按需展开；② 「规则词库」拆为 4 个独立子 Tab（`分类与目标` / `命名清洗与日期` / `垃圾与黑名单` / `AI 语义辅助`），一次只展示一类配置，375px~1440px 响应式无错位 |
| **AC-18** | **~~可选直连 AI 语义辅助~~（V1.3 已移除，由 AC-21 取代）** | 见 **AC-21**：V1.3 彻底移除所有直连 OpenAI/Ollama 接口与 `ai_assist` 配置，全面改为外部 AI 提示词导出 + JSON 导入闭环 |
| **AC-19** | **Prompt 导出 + AI JSON 导入闭环** | ① `POST /api/v1/plans/{id}/ai-prompt`（含 `_rules` 模式）生成含待确认条目/规则摘要与严格 JSON 输出模板的 Prompt；② `POST /api/v1/plans/{id}/ai-import` 自动剥离 Markdown 代码块围栏，`dry_run=true` 返回精确 `item_diffs` + `rule_diffs` 且零写库，`dry_run=false` 正确回填条目 `ai_suggestion` 并应用规则增删改（新增/更新/删除分类、增删关键词/清洗前缀/广告词）；③ 强安全拦截：AI 尝试输出 `trash`/`junk`、删除唯一 `fallback`、注入 `..` 或修改 `ark_locked` 条目均标记 `blocked` 不生效，绝不自动修改 `decision_status` 或自动执行；非法 JSON 返回 `400 INVALID_AI_JSON` |
| **AC-20** | **动态原因 Tab 与极简 UI 减负** | ① 工作台仅常驻「全部待确认」Tab，其余原因 Tab 计数为 `0` 时完全隐藏，只渲染计数 `> 0` 的 Tab（当前激活 Tab 归零时自动切回全部）；② 「方案总览与安全执行」及各页清理多余长备注、重复按钮与冗余副标题，布局极简清晰；③ 工作台与规则页均提供「导出 Prompt / 导入 AI JSON（预览 Diff 后应用）」完整交互；日夜模式与 375px~1440px 响应式正常 |
| **AC-21** | **彻底移除直连 AI 接口与配置** | ① 后端彻底移除 `POST /api/v1/ai/test`、`POST /api/v1/plans/{id}/items/ai-suggest`（访问均返回 `404`）、`RuleConfig.ai_assist` 字段及直连 OpenAI HTTP 客户端代码；② 前端彻底移除 API URL/Model/Key 配置表单及直连 AI 触发按钮（保留已导入 `ai_suggestion` 的展示与「采纳建议」按钮）；③ `GET/PUT /api/v1/rules` 响应中不再包含 `ai_assist` |
| **AC-22** | **目录 CID 采样出 Prompt &「AI 提示词与导入」专页** | ① 新增 `POST /api/v1/ai/prompt-from-cid`：填入 `target_cid`（或 `target_key`）可复用本地同 CID 缓存快照（`force_refresh=false`）或通过 Ark 临时扫描采样真实目录结构与文件样本（扫描后 `defer DELETE` 清理临时目标、校验熔断/忙锁），输出含当前规则 + 真实样本（附带试跑命中/未命中标记）+ 严格 `rule_changes` JSON 模板的 Prompt；② 规则词库第 4 子 Tab 正式更名为「AI 提示词与导入」，内置「按 CID 采样 / 按当前方案 / 仅规则」生成 Prompt 与「粘贴 JSON → 预览 Diff → 确认应用」一体化闭环 |
| **AC-23** | **双向无端口跳转 & Ark 日期折叠代理** | ① `6656` 侧边栏跳转按钮文案改为 `整理与归档中心`（零端口号字样），`6657` 侧边栏增加 `返回方舟`（零端口号字样），Ark Go 后端零改动；② `GET/PUT /api/v1/ark-date-archive/config`、`POST /api/v1/ark-date-archive/preview`、`POST /api/v1/ark-date-archive/run` 正确代理 Ark 对应接口，支持 7 天保留策略与手动预览/执行 |
| **AC-24** | **源/成品库分离、增量过滤与安全清壳** | ① `default_output_root_cid` 与单次/定时 `output_root_cid` 生效：跨根目录执行时传给 Ark `exec-csv` 的 `root_cid` 为 `output_root_cid` 且每条带 `fid + src_cid`（保留完整回滚），留空退回原地整理；② `recent_days > 0` 准确仅保留最近 N 天 `YYYY-MM-DD` 日期目录文件，`GET /api/v1/targets` 自动列出 Ark `历史归档`；③ 搬空旧日期壳生成 `exec_phase=4` 收尾清理项，单测校验同壳存在失败/跳过/`ark_locked` 时严禁删除该壳 |
| **AC-25** | **成品库 SHA1 跨库查重索引** | ① `POST /api/v1/output-index/sync` 扫描成品库写入 `archived_sha1_index`（`defer DELETE` 清理临时目标），`GET /api/v1/output-index/stats` 返回准确索引计数；② `exec` 搬运成功后自动增量写入 `archived_sha1_index`；③ 再次从源目录建方案时，与成品库同 SHA1 的新文件零额外请求命中跨库查重，归入 `待删除/重复文件/` 并注明成品库已有路径 |
| **AC-26** | **常用整理目录增删管理** | ① `POST /api/v1/targets` 校验 `name` + `cid` 非空（空值返回 `400 VALIDATION_ERROR`），代理 Ark `POST /api/v1/organizer/targets` 返回 `201`（含 `target_key="custom:..."` 与 `deletable=true`）；② `DELETE /api/v1/targets/{id}` 拒绝 `sys:`/`src:` 非自定义目标（返回 `400`），合法 ID 代理 Ark `DELETE /api/v1/organizer/targets/{id}`（Ark 后端零改动）；③ 前端新建扫描、定时任务与 AI 提示词采样三处均提供 `+ 管理常用目录` 弹窗入口，增删后自动同步刷新全部目标下拉框 |
| **AC-27** | **外部来源日期折叠 & 高质感分段 UI 升级** | ① 后端新增 `GET /api/v1/ark-sources` 只读代理 Ark `GET /api/v1/sources`（返回 `id/name/type/detail/enabled`，Ark 不可达返回 `502`），`ark-date-archive/config` 完整读写 `extra_source_ids` 与 `retention_mode`（`days`/`current_month`），Ark Go 后端零改动；② 前端 4 处平铺页收拢为 Segmented Pill 切换（定时页：`内容定时归档`/`Ark 日期折叠`；AI 页：`① 生成提示词`/`② 导入 AI JSON`；审计页：`执行批次`/`回收站审计`；总览页：`分类概览`/`方案明细`），日期折叠支持勾选外部监控来源；③ 布尔开关改用滑动 Toggle Switch、多选项改用 Selectable Chip，日间冷灰画布+纯白卡片层级清晰、横平竖直对齐与双主题高对比度，`go test ./...` 与 `node --check` 通过 |

---

## 8. V1.1 迭代增量契约（向后兼容 V1.0）

### 8.1 移除 6656（Ark）旧「目录整理」前端入口
- **允许改动范围**：仅 `web/dist/index.html`、`web/dist/app.js`（以及按需精简 `web/dist/app.css`）；**严禁改动任何 Ark Go 后端代码与 `/api/v1/organizer/*` 路由**。
- **页面行为**：
  - 移除侧边栏与移动端底栏的原 `data-tab="organize"` 按钮及 `#view-organize` 视图面板，移除 `app.js` 中对旧目录整理面板的初始化/轮询。
  - 在侧边栏提供一个外链快捷入口「整理归档中心 (6657)」，动态拼接当前 `window.location.protocol + '//' + window.location.hostname + ':6657'` 新标签页打开（`target="_blank" rel="noopener"`）。

### 8.2 6657 日间 / 夜间模式切换
- `<html data-theme="dark">` 支持切换为 `data-theme="light"`，并将选择持久化到 `localStorage.getItem('archiver_theme')`（默认 `dark`）。
- 顶栏右侧增加主题切换按钮（纯 SVG 太阳/月亮图标 + 文案），同步切换 `<meta name="theme-color">`（`#0F172A` / `#F8FAFC`）。
- `web_archiver/dist/app.css` 定义完整的 `[data-theme="light"]` CSS 变量覆盖，确保卡片、表格、Badge、状态胶囊、弹窗、Toast 与输入框在日间模式下对比度 ≥ 4.5:1。

### 8.3 动态分类体系（扩展 `RuleConfig`）

#### `CategoryRule` JSON Schema
```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "CategoryRule",
  "type": "object",
  "required": ["id", "name", "target_path", "mode", "default_action", "priority", "enabled"],
  "properties": {
    "id": { "type": "string", "description": "唯一标识，如 cat_hotel / cat_custom_1" },
    "name": { "type": "string", "minLength": 1, "maxLength": 48, "description": "分类展示名，作为 PlanItem.category 与统计键" },
    "target_path": { "type": "string", "minLength": 1, "description": "相对根目录的目标目录前缀（禁止包含 ..）" },
    "mode": {
      "enum": ["junk", "quarantine", "keyword_sub", "archive", "date_tree", "fallback"],
      "description": "junk=垃圾直删; quarantine=旧资源与查重隔离; keyword_sub=关键词/子目录归类; archive=压缩包; date_tree=按年月归档; fallback=兜底待确认"
    },
    "default_action": {
      "enum": ["file_move", "folder_move", "trash", "cleanup", "delete"]
    },
    "keywords": {
      "type": "array",
      "items": { "type": "string" },
      "description": "一级匹配关键词（大小写不敏感，命中即归入该分类）"
    },
    "extensions": {
      "type": "array",
      "items": { "type": "string" },
      "description": "可选扩展名匹配，如 [\".zip\", \".rar\"]"
    },
    "sub_rules": {
      "type": "array",
      "items": {
        "type": "object",
        "required": ["folder", "keywords"],
        "properties": {
          "folder": { "type": "string" },
          "keywords": { "type": "array", "items": { "type": "string" } }
        }
      },
      "description": "二级子目录关键词规则（如作者/主题/压缩包子类）"
    },
    "priority": { "type": "integer", "minimum": 1, "maximum": 999, "description": "数值越小优先级越高" },
    "enabled": { "type": "boolean", "default": true },
    "builtin": { "type": "boolean", "default": false, "description": "预置模板分类可改名/改词库/改路径，fallback 类不可全部删除" }
  }
}
```

#### 规则引擎与向后兼容约定
- `RuleConfig` 新增字段：
  - `"categories": CategoryRule[]`（默认预置 6 类：`待清理[junk,p=10]`、`待删除[quarantine,p=20]`、`大神约拍与私拍泄密[keyword_sub,p=30]`、`压缩包[archive,p=40]`、`酒店偷拍[date_tree,p=50]`、`过渡待定[fallback,p=99]`）。
  - `"ai_assist": AIAssistConfig`（见 8.5）。
- **平滑兼容**：
  - 数据库老记录缺少 `categories` 时，服务端 `Normalize()` 自动以默认 6 类 + 原 `author_rules` 生成 `categories`；
  - `author_rules` 保留作兼容镜像字段（更新 `mode="keyword_sub"` 主预设的 `sub_rules` 时双向同步）；
  - `PlanItem.category`、`ItemDecisionRequest.category`、`BatchDecisionRequest.category` 不再写死为 6 个枚举值，服务端改为校验非空且不包含路径穿越 `..`（优先匹配当前 `categories` 对应 `target_path` 与 `default_action`）。
  - 自定义分类（如用户新增 `工作文档`、`电影资源`）按 `priority` 参与规则匹配：命中 `keywords` 或 `extensions`（或 `sub_rules`）即按其 `target_path` 与 `default_action` 生成目标路径（若 `mode="date_tree"` 同样享有按年月与跨月不拆散能力）。
- 新增端点 `POST /api/v1/rules/reset-categories` → `200` 恢复默认预设分类列表并返回最新 `RuleConfig`（不影响用户已配置的 `ai_assist`）。

### 8.4 「方案总览」与「规则词库配置」UI 重构减负规范

#### 1) 方案总览与执行（三段式清晰主线）
1. **第一段 · 扫描与方案头**：紧凑单行工具栏，只保留「当前方案选择 + 快照文件数/更新时间」与「新建扫描」「零请求重算」两个主操作。
2. **第二段 · 分类与处理摘要**：
   - 精简 4 张核心 KPI 卡：`待人工确认`（点击直达工作台）、`可回滚移动/改名`、`直删 115 回收站`、`Ark 锁定/跳过`；
   - 动态分类摘要网格：按 `RuleConfig.categories` + `plan.category_counts` 动态渲染，每张卡片展示分类名、条目数与默认动作标签，点击直接过滤预览或跳转工作台。
3. **第三段 · 两步安全执行主栏**：
   - 主操作区只保留「当前预演状态徽章」+「第一步：预演 Dry Run」+「第二步：安全正式执行」；
   - `执行范围 / 批大小 / 批间隔 / 刷新Ark快照 / SHA1回写` 收纳入**默认折叠**的 `<details>` / 折叠面板「高级执行参数」。
   - 「全量方案条目预览」收纳为**默认折叠/按需展开**区域（或切换子视图），不与核心执行主线混堆在同一屏。

#### 2) 规则词库配置（4 个独立子 Tab，一次只看一类）
顶部固定展示页面标题与「保存规则」「保存并重算当前方案」按钮，下方通过子 Tab 隔离 4 组配置：
1. **Tab 1 · `分类与目标`**：动态 `categories` 列表（展示优先级、分类名、模式标签、目标路径、默认动作、关键词数量、启用开关），支持新增/编辑弹窗、删除自定义分类、一键「恢复默认分类模板」。
2. **Tab 2 · `命名清洗与日期`**：`delete_before_year`（旧资源直入待删除年份阈值）、`strip_prefixes`（冗余前缀与标签清洗列表）。
3. **Tab 3 · `垃圾与黑名单`**：`ad_exts`、`ad_keywords`、`ad_keyword_max_mb`、`small_video_mb`、`small_video_dirs`、`dedup_keep_policy`。
4. **Tab 4 · `AI 语义辅助`**：OpenAI 兼容接口配置表单（启用开关、Base URL、Model、API Key 密码框留空不覆盖、超时秒数、单批上限）+「测试连通性」按钮 + 安全边界说明提示。

### 8.5 可选 AI 语义辅助契约

#### `AIAssistConfig` JSON Schema（挂载于 `RuleConfig.ai_assist`）
```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "AIAssistConfig",
  "type": "object",
  "properties": {
    "enabled": { "type": "boolean", "default": false },
    "base_url": { "type": "string", "default": "http://127.0.0.1:11434/v1", "description": "OpenAI 兼容 API 根地址（支持 Ollama / LM Studio / DeepSeek / OpenAI）" },
    "model": { "type": "string", "default": "qwen2.5:7b" },
    "api_key": { "type": "string", "description": "仅 PUT 写入使用；留空表示保留原密钥，传 \"__CLEAR__\" 清空；GET 响应永远为空字符串" },
    "has_api_key": { "type": "boolean", "readOnly": true, "description": "GET 响应回传，指示服务端是否已保存密钥" },
    "timeout_sec": { "type": "integer", "minimum": 5, "maximum": 120, "default": 30 },
    "max_batch_items": { "type": "integer", "minimum": 1, "maximum": 50, "default": 20 }
  }
}
```

#### `AISuggestion` JSON Schema（挂载于 `PlanItem.ai_suggestion`，无建议时为 `null` 或省略）
```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "AISuggestion",
  "type": "object",
  "required": ["category", "suggested_name", "confidence", "reason", "model", "generated_at"],
  "properties": {
    "category": { "type": "string", "description": "必须命中当前已启用的非 trash 分类名" },
    "sub_bucket": { "type": "string", "description": "可选子目录或年月，如 2026-10 / 唐伯虎" },
    "suggested_name": { "type": "string", "description": "清洗建议文件名或目录名（禁止包含路径分隔符或 ..）" },
    "confidence": { "type": "number", "minimum": 0, "maximum": 1 },
    "reason": { "type": "string", "maxLength": 200 },
    "model": { "type": "string" },
    "generated_at": { "type": "integer" }
  }
}
```

#### 新增端点与错误码
1. **`POST /api/v1/ai/test`**
   - Request（可选，传空 `{}` 时使用已保存配置；若传入字段则按临时参数测试，未传 `api_key` 时复用已保存密钥）：
     ```json
     { "base_url": "http://127.0.0.1:11434/v1", "model": "qwen2.5:7b", "api_key": "", "timeout_sec": 15 }
     ```
   - Response `200`：
     ```json
     { "ok": true, "model": "qwen2.5:7b", "latency_ms": 185, "reply_preview": "ok" }
     ```
2. **`POST /api/v1/plans/{id}/items/ai-suggest`**
   - Request：
     ```json
     { "item_ids": ["pln_xxx_i00001", "pln_xxx_i00002"] }
     ```
   - Response `200`：
     ```json
     {
       "succeeded": 2,
       "failed": 0,
       "results": [
         {
           "item_id": "pln_xxx_i00001",
           "ai_suggestion": {
             "category": "酒店偷拍",
             "sub_bucket": "2026-10",
             "suggested_name": "2026-10-05清晰示例标题.mp4",
             "confidence": 0.88,
             "reason": "文件名含日期与场景词",
             "model": "qwen2.5:7b",
             "generated_at": 1796270000
           },
           "error": ""
         }
       ]
     }
     ```
- **新增错误码**：
  - `409 AI_DISABLED`：未开启 `ai_assist.enabled` 时调用 `/ai-suggest`。
  - `400 AI_BATCH_TOO_LARGE`：`item_ids` 数量超过 `ai_assist.max_batch_items`。
  - `502 AI_UPSTREAM_ERROR`：上游 OpenAI 兼容接口不可达、超时或返回非合法 JSON。
- **后端安全红线（强制校验）**：
  1. 仅使用 Go 标准库 `net/http` 调用 `<base_url>/chat/completions`，不引入新第三方依赖；
  2. AI 输出经严格白名单清洗：分类必须匹配已启用分类且 `default_action != "trash"`（严禁 AI 建议直删回收站）；`suggested_name` 与 `sub_bucket` 严禁包含 `..` 或 Windows 非法字符；
  3. `/ai-suggest` 仅写入 `ai_suggestion` 字段，**绝不改变 `decision_status` / `dst_path` / `action_type`**，必须由用户在前端点击「采纳建议」后通过 `PATCH /api/v1/plans/{id}/items/{item_id}` 显式确认。
  4. `ark_locked=true` 的条目自动跳过不发给 AI。

---

## 9. V1.2 迭代增量契约（Prompt 导出/JSON 导入闭环 & 极简 UI）

> 严格保持 AC-01（Ark Go 后端零侵入）与 V1.0/V1.1 全部既有接口向后兼容。

### 9.1 Prompt 导出 + AI JSON 导入闭环

为支持用户将待确认条目与当前规则发给任意外部 AI（网页端 DeepSeek、ChatGPT、本机模型等，规避云端 API 内容风控），并把 AI 生成的 JSON 安全导入回填建议与增删改规则，新增以下 2 个端点：

#### 1) 导出标准 Prompt：`POST /api/v1/plans/{id}/ai-prompt`
- 路径参数 `{id}`：常规方案 `plan_id`，或特殊值 `_rules`（无扫描方案时仅导出当前规则供 AI 规划规则增删改）。
- Request JSON Schema（`AIPromptExportRequest`，字段均可选，传 `{}` 使用默认值）：
  ```json
  {
    "$schema": "https://json-schema.org/draft/2020-12/schema",
    "title": "AIPromptExportRequest",
    "type": "object",
    "properties": {
      "item_ids": { "type": "array", "items": { "type": "string" }, "description": "指定条目ID；为空时自动取待确认条目" },
      "review_only": { "type": "boolean", "default": true },
      "max_items": { "type": "integer", "minimum": 1, "maximum": 300, "default": 80 },
      "include_rules": { "type": "boolean", "default": true },
      "user_note": { "type": "string", "maxLength": 500, "description": "用户附加给 AI 的额外整理意图" }
    }
  }
  ```
- Response `200`（`AIPromptExportResponse`）：
  ```json
  {
    "prompt": "你是网盘目录整理助手，请根据以下现有规则与待确认条目，仅返回严格 JSON ...",
    "item_count": 25,
    "rule_category_count": 6,
    "char_count": 3420
  }
  ```
- 后端组装规则：自动排除 `ark_locked=true` 条目；导出的 Prompt 必须内嵌清晰的当前分类/关键词/前缀清单、待确认条目表（`item_id / src_path / current_category / review_reason`），以及 9.1.2 节规定的严格 JSON 输出模板与安全禁令（禁止 `trash`、`..`）。

#### 2) 导入 AI JSON（先预览 Diff，确认后应用）：`POST /api/v1/plans/{id}/ai-import`
- 路径参数 `{id}`：常规方案 `plan_id`，或 `_rules`（仅预览/应用规则变更）。
- Request JSON Schema（`AIImportRequest`）：
  ```json
  {
    "$schema": "https://json-schema.org/draft/2020-12/schema",
    "title": "AIImportRequest",
    "type": "object",
    "required": ["raw_text"],
    "properties": {
      "raw_text": { "type": "string", "minLength": 2, "description": "粘贴的 AI 回复原文，后端自动剥离 ```json 代码块围栏" },
      "dry_run": { "type": "boolean", "default": true, "description": "true=仅校验并返回Diff预览不落库；false=正式应用合法项" },
      "apply_rules": { "type": "boolean", "default": true },
      "apply_items": { "type": "boolean", "default": true },
      "recompute_after_rules": { "type": "boolean", "default": false, "description": "仅 dry_run=false 且规则有变更且非 _rules 时触发 0 请求重算" }
    }
  }
  ```
- AI 输出标准 JSON 载荷（Prompt 内指导 AI 生成，`item_suggestions` 与 `rule_changes` 至少存在其一）：
  ```json
  {
    "item_suggestions": [
      {
        "item_id": "pln_xxx_i00001",
        "category": "酒店偷拍",
        "sub_bucket": "2026-10",
        "suggested_name": "2026-10-05清晰示例标题.mp4",
        "confidence": 0.9,
        "reason": "标题含明确日期特征"
      }
    ],
    "rule_changes": [
      {
        "op": "add_category",
        "category": "户外纪录",
        "target_path": "户外纪录",
        "mode": "keyword_sub",
        "default_action": "file_move",
        "priority": 35,
        "values": ["露营", "徒步"]
      },
      {
        "op": "add_keywords",
        "category": "大神约拍与私拍泄密",
        "sub_folder": "唐伯虎",
        "values": ["新别名"]
      },
      {
        "op": "remove_keywords",
        "category": "大神约拍与私拍泄密",
        "sub_folder": "唐伯虎",
        "values": ["误杀词"]
      },
      {
        "op": "delete_category",
        "category": "临时分类"
      },
      {
        "op": "add_strip_prefixes",
        "values": ["最新精选"]
      },
      {
        "op": "remove_strip_prefixes",
        "values": ["误清前缀"]
      },
      {
        "op": "add_ad_keywords",
        "values": ["推广导航"]
      },
      {
        "op": "remove_ad_keywords",
        "values": ["误杀广告词"]
      }
    ]
  }
  ```
  - `rule_changes[].op` 合法枚举：
    `add_category` | `update_category` | `delete_category` | `add_keywords` | `remove_keywords` | `add_strip_prefixes` | `remove_strip_prefixes` | `add_ad_keywords` | `remove_ad_keywords`
- Response `200`（`AIImportResponse`）：
  ```json
  {
    "dry_run": true,
    "applied": false,
    "valid_item_count": 1,
    "blocked_item_count": 0,
    "valid_rule_count": 2,
    "blocked_rule_count": 0,
    "item_diffs": [
      {
        "item_id": "pln_xxx_i00001",
        "src_path": "待整理/示例.mp4",
        "current_category": "过渡待定",
        "suggested_category": "酒店偷拍",
        "suggested_sub_bucket": "2026-10",
        "suggested_name": "2026-10-05清晰示例标题.mp4",
        "confidence": 0.9,
        "reason": "标题含明确日期特征",
        "status": "valid",
        "error": ""
      }
    ],
    "rule_diffs": [
      {
        "index": 0,
        "op": "add_category",
        "target": "户外纪录",
        "summary": "新增分类「户外纪录」→ 户外纪录/（关键词：露营、徒步）",
        "before": "",
        "after": "户外纪录 (keyword_sub, file_move, 关键词: 露营, 徒步)",
        "status": "valid",
        "error": ""
      }
    ],
    "recomputed": false,
    "plan": null,
    "rules": {}
  }
  ```
- **新增错误码**：`400 INVALID_AI_JSON`（无法提取合法 JSON 或 `item_suggestions` 与 `rule_changes` 均为空）。
- **强制安全红线（`dry_run=true/false` 均执行相同校验）**：
  1. **禁止直删 `trash`**：`add_category`/`update_category` 试图设 `default_action="trash"` 或 `mode="junk"`，或 `item_suggestions` 指向 `default_action="trash"` 的分类 → 标记 `status="blocked"` 并说明原因，绝不应用；
  2. **禁止路径穿越与非法字符**：`target_path`/`category`/`sub_folder`/`sub_bucket`/`suggested_name` 含 `..`、以 `/` 或 `\` 开头、或含 Windows 非法字符 → 标记 `status="blocked"`；
  3. **禁止删空兜底分类**：`delete_category` 目标为系统中最后一个 `mode="fallback"` 分类 → 标记 `status="blocked"`；
  4. **禁止自动执行与自动改状态**：`item_suggestions` 仅持久化写入 `PlanItem.ai_suggestion`（标记 `model="external_import"`），**绝不修改 `decision_status` / `dst_path` / `action_type`**；`ark_locked=true` 的条目标记 `status="blocked"` 跳过；
  5. **规则与条目协同校验**：同一次导入中若 `rule_changes` 新增了某分类（且合法），同批 `item_suggestions` 可引用该新分类名。

### 9.2 极简 UI 与动态原因 Tab 规范（美工）

1. **工作台动态原因 Tab（消除全 `0` 写死 Tab）**：
   - `#review-reason-tabs` 仅常驻 1 个「全部待确认」Tab（带总计数）；
   - 其余原因 Tab（`undated_desc` / `undated_batch` / `undated_seq` / `pending_unclear` / `suspected_dup` / `multi_rule_conflict` / `pre2020_check`）由 JS 根据 `plan.review_reason_counts` **动态渲染**：**计数为 `0` 的原因 Tab 一律隐藏不显示**；若当前选中的 Tab 计数归零，自动切回「全部待确认」。
   - 工作台工具栏提供「导出 Prompt」与「导入 AI JSON」入口按钮，配合弹窗完成「复制/下载 Prompt → 粘贴 JSON → 预览 Diff（条目建议 + 规则变更分栏展示，红色标注 blocked 项）→ 确认应用（可选同步重算）」。
2. **「方案总览与安全执行」极简重构（去掉堆砌与多余备注）**：
   - **砍掉多余文案与重复按钮**：移除各卡片下的长段说明备注（`.card-desc` 解释墙、KPI 副标题小字、`1 · / 2 · / 3 ·` 冗余胶囊标签），移除与顶栏重复的「新建扫描」「零请求重算」按钮；
   - **清爽三块布局**：
     1. **顶行执行主栏**：方案名 + 文件数 | 预演状态点 +「预演 Dry Run」「正式执行」主按钮 + 折叠按钮「执行参数」；
     2. **精简 4 数字指标行**：`待确认`（点击跳工作台）/ `可移动` / `进回收站` / `已锁定`，仅数字 + 简短标签，无多余副文本；
     3. **动态分类统计区**（紧凑简洁卡片，点击直接展开并筛选明细）+ 底部折叠条「方案明细（N 条）」。
3. **全局视觉减负**：
   - 同步精简「执行历史」「定时归档」「规则词库」页的冗长说明备注，仅在不可逆危险确认（如直删回收站弹窗）保留精炼警示；
   - 「规则词库」页顶栏同样提供「导出 Prompt / 导入 AI JSON」入口（对接 `/api/v1/plans/_rules/ai-prompt` 与 `/ai-import`），无扫描方案时也能用外部 AI 快速维护分类与词库。

---

## 10. V1.3 迭代增量契约（移除直连 AI + 目录 CID 采样出提示词）

> 严格保持 AC-01（Ark Go 后端零侵入），本章节取代第 8.5 节直连 AI 配置与接口。

### 10.1 彻底移除直连 AI 接口与配置
- **后端移除**：
  - 删除路由 `POST /api/v1/ai/test` 与 `POST /api/v1/plans/{id}/items/ai-suggest`（访问均走默认 `404 NOT_FOUND`）；
  - 删除 `RuleConfig.ai_assist` 字段、`AIAssistConfig` 结构体及 `internal/archiver/ai.go` 中直连 OpenAI 兼容 API 的 HTTP 客户端逻辑（读取历史 DB 旧规则 JSON 时忽略未知字段 `ai_assist`，保证平滑兼容）；
  - 删除对应错误码 `AI_DISABLED`、`AI_BATCH_TOO_LARGE`、`AI_UPSTREAM_ERROR`。
- **保留项**：
  - 保留 `PlanItem.ai_suggestion` 字段及前端「采纳建议」按钮（供 9.1 外部 AI JSON 导入回填条目建议）；
  - 保留 `POST /api/v1/plans/{id}/ai-prompt` 与 `POST /api/v1/plans/{id}/ai-import` 全部功能与安全红线。
- **前端移除**：
  - 彻底移除规则页的 OpenAI Base URL / Model / API Key / 测试连通配置表单；
  - 彻底移除工作台上的单条「AI 建议」与批量「批量 AI 建议」直连触发按钮。

### 10.2 按目录 CID 采样生成提示词：`POST /api/v1/ai/prompt-from-cid`

允许用户在「AI 提示词与导入」页直接输入网盘目录 `CID`（或快捷选择 Ark 已有目标），由后端采样该目录的真实子目录与文件结构并结合现有规则试跑情况，输出一份高质量 Prompt 给外部 AI 生成规则补充 JSON。

#### Request JSON Schema（`AICIDPromptRequest`）
```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "AICIDPromptRequest",
  "type": "object",
  "properties": {
    "target_cid": { "type": "string", "description": "115 目录 CID（target_cid 与 target_key 至少填一个）" },
    "target_key": { "type": "string", "description": "Ark 已有目标 key（如 custom:ot_123）" },
    "depth": { "type": "integer", "minimum": 1, "maximum": 10, "default": 4 },
    "max_samples": { "type": "integer", "minimum": 10, "maximum": 300, "default": 120 },
    "force_refresh": { "type": "boolean", "default": false, "description": "false 时优先复用本地已有同 root_cid 方案快照（0次115请求）" },
    "user_note": { "type": "string", "maxLength": 500, "description": "用户附加整理意图" }
  }
}
```

#### Response `200`（`AICIDPromptResponse`）
```json
{
  "prompt": "...",
  "target_cid": "31234567890",
  "source": "ark_scan",
  "total_files_scanned": 1840,
  "sampled_dirs": 42,
  "sampled_files": 120,
  "unmatched_sample_count": 38,
  "rule_category_count": 6,
  "char_count": 5120
}
```
- `source` 枚举：`"cached_plan_snapshot"`（命中本地已有同 CID 快照，0 次 115 请求）| `"ark_scan"`（通过 Ark 临时扫描采样）。

#### 后端执行与采样规范
1. **快照获取**：
   - 参数校验：`target_cid` 与 `target_key` 均为空返回 `400 VALIDATION_ERROR`；
   - 若 `force_refresh=false` 且 `archiver.db` 中存在同 `root_cid` 的已落盘快照，直接读取该快照采样（`source="cached_plan_snapshot"`，0 次 Ark/115 请求）；
   - 否则先检查 Ark `GET /api/v1/organizer/center/state`（忙碌返回 `409 ARK_ORGANIZE_BUSY`）与 `GET /api/v1/settings/p115`（熔断返回 `409 ARK_P115_CIRCUIT_OPEN`），通过 Ark 现有接口扫描并导出 JSON 快照（若传裸 `target_cid`，自动建临时目标 `tmp_sample_<CID>` 并在 `defer` 中 `DELETE` 清理，不新建持久化方案）。
2. **代表性采样与试跑标注**：
   - 提取样本目录结构清单（去重后最多 60 个代表性相对目录路径）；
   - 对快照在内存中跑一次只读 `ComputePlan`（零落库），优先抽取**落入 `fallback`/待确认/未标注日期**的文件样本（占采样配额前 60%），再均匀抽取其他已命中分类的代表性文件样本补足至 `max_samples` 条；
   - 每条样本输出 `相对路径 | 体积 | 当前规则试跑结果（分类/待确认原因）`，让外部 AI 精准识别缺漏的分类、作者/关键词、清洗前缀与广告词。
3. **Prompt 输出规范**：
   - 必须内嵌：当前 `RuleConfig` 摘要（分类、关键词、清洗前缀、广告词）、代表性目录清单、采样文件与试跑命中表、`user_note`（如有）、以及第 9.1.2 节的严格 `rule_changes` JSON 输出模板与安全禁令（严禁 `trash`/`junk`/`..`）。

### 10.3 「AI 提示词与导入」子 Tab 极简交互规范（美工）
- 规则词库页 4 个子 Tab 正式定稿为：`分类与目标` | `命名清洗与日期` | `垃圾与黑名单` | **`AI 提示词与导入`**（原「AI 语义辅助」位置直接替换）。
- **「AI 提示词与导入」子 Tab 上下两块极简布局**（无多余长备注墙）：
  1. **块 1 · 生成提示词**：
     - 模式切换：`目录 CID 采样`（默认，支持 Ark 目标下拉快选或手填 CID、深度默认 4、样本上限默认 120、「强制重扫」勾选框、附加说明输入） | `当前方案待确认项` | `仅当前规则`；
     - 操作按钮：「生成提示词」→ 完成后展示精简统计胶囊（`来源 / 扫描文件数 / 采样目录 / 采样文件 / 未清晰命中`）+ Prompt 只读文本框 +「一键复制」「下载 .txt」。
  2. **块 2 · 导入 AI JSON**：
     - 粘贴外部 AI 返回文本 → 「预览 Diff」（调用 `POST /api/v1/plans/{plan_or__rules}/ai-import`，`dry_run: true`）→ 展示规则变更 Diff 与条目建议 Diff（标红 `blocked` 拦截项）→ 「确认应用」（`dry_run: false`，有当前方案时提供“应用后同步重算”勾选）。
- 同步清理工作台与规则页顶栏多余的重复按钮：工作台保留紧凑的「AI 提示词 / 导入」快捷入口（可一键切到该 Tab 或打开同一闭环）。

---

## 11. V1.4 迭代增量契约（两段式归档闭环：7 天缓冲 + 源/成品库分离 + 跨库查重）

> 严格保持 AC-01（Ark Go 后端零侵入）与 V1.0~V1.3 全部既有接口向后兼容。

### 11.1 双向无端口跳转
- **Ark 6656（仅改 `web/dist/index.html`）**：侧边栏外链按钮文案改为 **`整理与归档中心`**（去掉 `(6657)` 端口字样），运行时仍动态跳转 `window.location.protocol + '//' + window.location.hostname + ':6657'`。
- **Archiver 6657（`web_archiver/dist/index.html` & `app.js`）**：侧边栏底部新增返回链接 **`返回方舟`**（去掉端口号字样），动态跳转 Ark 地址（`window.location.protocol + '//' + window.location.hostname + ':6656'` 或按 `/api/v1/status` 中 `ark_base_url` 的端口解析）。

### 11.2 收编 Ark「按日期折叠归档」（代理 Ark 现有接口，7 天缓冲）
为让 6656 页面保持极简并支持「先留 7 天在解压输出、旧日期折叠进历史归档、再由中心精归档」，中心新增以下 4 个代理端点（底层直接转发至 Ark 既有 `/api/v1/organizer/*`，Ark 后端零改动；Ark 不可达返回 `502 ARK_UNREACHABLE`）：

| 方法与路径 | 代理目标（Ark） | 说明 |
|---|---|---|
| `GET /api/v1/ark-date-archive/config` | `GET /api/v1/organizer/config` | 读取 Ark 日期归档配置（`auto_enabled`、`retention_mode`、`retention_days`、`clean_empty`、`include_cloud`、`include_local`、`cloud_categories`、`local_categories`、`extra_source_ids`、`last_auto_key`） |
| `PUT /api/v1/ark-date-archive/config` | `PUT /api/v1/organizer/config` | 保存 Ark 日期归档配置（前端提供「推荐 7 天缓冲」快捷预设：`retention_mode="days"`, `retention_days=7`, `clean_empty=true`, `include_cloud=true`, `cloud_categories=["offline","output","archive"]`） |
| `POST /api/v1/ark-date-archive/preview` | `POST /api/v1/organizer/preview` | 手动预览可折叠的旧日期目录（返回 `OrganizePlan`：`actions[]`, `move_count`, `empty_count`, `skipped_active`） |
| `POST /api/v1/ark-date-archive/run` | `POST /api/v1/organizer/run` | 手动立即执行日期折叠归档（返回 `OrganizeResult`：`moved_count`, `deleted_empty`, `skipped_active`, `failed_count`, `errors`） |

### 11.3 「源目录 + 成品输出目录（`output_root_cid`）」分离、增量日期过滤与安全清壳

#### 1) Schema 增量字段（全部向后兼容）
- **`RuleConfig` 新增**：
  - `"default_output_root_cid": ""`（string：默认成品输出库根目录 CID；留空 = 原地整理）
  - `"auto_clean_empty_date_shells": true`（boolean：跨根目录搬空旧 `YYYY-MM-DD` 日期壳后是否自动追加收尾清理）
- **`ScanRequest` 与 `ScheduleConfig` 新增**：
  - `"output_root_cid": ""`（string：本次/本定时任务的成品输出目录 CID；留空自动继承 `RuleConfig.default_output_root_cid`；仍为空则退回 `root_cid` 原地整理）
  - `"recent_days": 0`（integer，`0..365`：`0` = 全量；`> 0` 时仅纳入最近 N 天内的 `YYYY-MM-DD` 日期子目录文件，支持匹配嵌套路径如 `解压输出/2026年/2026-12/2026-12-01/...` 或 `2026-12-01/...`）
- **`PlanSummary` 新增**：
  - `"output_root_cid": ""`（string：实际生效的输出根目录 CID，原地整理时等于 `root_cid`）
  - `"recent_days": 0`（integer）
- **`PlanItem.exec_phase` 扩展**：枚举 `[0, 1, 2, 3, 4]`（新增 `4` = 跨目录搬空旧日期壳收尾清理 `trash`）。
- **`GET /api/v1/targets` 补充**：自动读取 Ark `cloud_history_cid`，新增预设目标 `{"target_key":"sys:cloud:history","name":"历史归档","kind":"cloud","cid":"<cloud_history_cid>","depth":10,"source":"p115_system"}`（若 `cloud_history_cid` 非空）。

#### 2) 跨根目录执行与安全清壳规则
1. **跨根目录移动与回滚（零改 Ark）**：执行阶段 1/2/3 调用 Ark `POST /api/v1/organizer/center/exec-csv` 时，`root_cid` 传入 **`plan.output_root_cid`**（为空则退回 `plan.root_cid`）；因每条指令必传 `fid` + `src_cid`，Ark 原生 `ensurePath` 会在成品库下建目录并跨根目录移动，且 `rollback` 按 `src_cid` 完整还原至原源目录。
2. **Phase 4 搬空日期壳安全收尾**：
   - 仅当 `output_root_cid != "" && output_root_cid != root_cid` 且 `auto_clean_empty_date_shells == true` 时启用；
   - 识别快照中严格符合 `^\d{4}-\d{2}-\d{2}$` 且日期 `< 今天` 的日期目录壳，若该壳下所有文件均已规划移走或 `trash`（无 `ark_locked`、无 `pending_review`、无 `skipped`）且已知目录 CID，则追加 `action_type="trash"`, `exec_phase=4`, `is_dir=true`, `rollbackable=false`, `rule_reason="旧日期目录已全部归档至成品库，清理空壳"`；
   - **执行期动态复核铁律**：Phase 4 在 Phase 0/1/2/3 全部完成后运行；若该日期壳下任意一条前置文件任务失败、被跳过、取消或仍处于 `pending_review`，**执行器必须动态跳过该 Phase 4 条目，绝不删除非空日期壳**！且 Phase 4 同样受 `confirm_trash=true` 二次确认与 `run_trash_audit` 审计保护。

### 11.4 成品库 SHA1 跨库查重索引
- **独立存储表（`archiver.db`）**：
  ```sql
  CREATE TABLE IF NOT EXISTS archived_sha1_index (
    sha1 TEXT NOT NULL,
    output_root_cid TEXT NOT NULL,
    dst_path TEXT NOT NULL,
    name TEXT NOT NULL,
    size_bytes INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL,
    PRIMARY KEY (output_root_cid, sha1)
  );
  ```
- **新增端点**：
  1. `GET /api/v1/output-index/stats` → `200`
     ```json
     {
       "output_root_cid": "31234567890",
       "indexed_count": 1240,
       "last_synced_at": 1796280000
     }
     ```
  2. `POST /api/v1/output-index/sync`
     - Request：`{"output_root_cid": "", "depth": 10, "force_refresh": true}`（`output_root_cid` 留空取 `RuleConfig.default_output_root_cid`；仍为空返回 `400 VALIDATION_ERROR`）
     - 流程：校验 Ark `center/state` 非忙碌（`409 ARK_ORGANIZE_BUSY`）与 `governor.circuit_open == false`（`409 ARK_P115_CIRCUIT_OPEN`）→ 通过 Ark 临时目标 `tmp_idx_<CID>`（`defer DELETE` 清理）扫描并导出快照 → 批量 upsert 非空 `sha1` 记录到 `archived_sha1_index`；
     - Response `200`：
       ```json
       {
         "output_root_cid": "31234567890",
         "scanned_files": 1280,
         "indexed_sha1": 1240,
         "synced_at": 1796280000
       }
       ```
- **增量累积与规则引擎查重**：
  - 每次 `exec` 成功后，自动将成功移动至 `output_root_cid` 的非空 `sha1` 文件增量写入 `archived_sha1_index`；
  - 当 `output_root_cid != "" && output_root_cid != root_cid` 时，`ComputePlan` 加载该 `output_root_cid` 的 `archived_sha1_index`：若源目录文件 `sha1` 命中成品库索引，0 额外 API 请求直接归入 `待删除/重复文件/`（`action_type="delete"`, `group_key="dup_output_"+sha1`, `rule_reason="SHA1 已存在于成品库：<dst_path>"`）。

### 11.5 前端 V1.4 极简交付规范（美工）
保持 V1.2/V1.3 极简无废话风格，仅做 4 处精准增量：
1. **双向无端口跳转**：6656 侧边栏 `整理与归档中心` ↔ 6657 侧边栏 `返回方舟`；
2. **规则词库 → `分类与目标` 顶部精简输出库配置条**：配置 `default_output_root_cid`（默认成品输出目录 CID）、`auto_clean_empty_date_shells`（搬空日期壳自动清回收站开关），以及「同步成品库 SHA1 索引」按钮 + 已索引数量徽章；
3. **新建扫描弹窗 & 定时任务弹窗**：源目标下拉自动包含 Ark `历史归档`；新增「成品输出目录 CID（留空继承默认/原地整理）」与「仅扫最近 N 天日期目录（0=全量）」；
4. **定时归档页新增极简「Ark 日期折叠」卡片**：展示与编辑 Ark 日期归档配置（自动开关、保留天数默认 7 天、一键「推荐 7 天缓冲」预设、托管目录勾选）+ 「预览」「立即折叠」按钮，一处统管两段归档。

---

## 12. V1.5 迭代增量契约（常用整理目录增删管理）

> 严格保持 AC-01（Ark Go 后端零侵入），全部复用 Ark 既有 `/api/v1/organizer/targets` 接口。

### 12.1 `GET /api/v1/targets` 响应字段补充（向后兼容）
`TargetOption` 补充 2 个可选字段便于前端识别可删除项：
- `"id": ""`（string：仅 `source="organizer_target"` 时填充 Ark 目标 ID，如 `ot_xxx`）
- `"deletable": false`（boolean：仅 `source="organizer_target"` / `custom:` 自定义目标为 `true`，`p115_system` 与 `cloud_source` 为 `false`）

### 12.2 新增自定义常用目录管理端点

#### 1) 新增常用目录：`POST /api/v1/targets`
- Request JSON Schema（`CreateTargetRequest`）：
  ```json
  {
    "$schema": "https://json-schema.org/draft/2020-12/schema",
    "title": "CreateTargetRequest",
    "type": "object",
    "required": ["name", "cid"],
    "properties": {
      "name": { "type": "string", "minLength": 1, "maxLength": 64, "description": "常用目录名称" },
      "cid": { "type": "string", "minLength": 1, "maxLength": 64, "description": "115 目录 CID" },
      "depth": { "type": "integer", "minimum": 1, "maximum": 10, "default": 10 }
    }
  }
  ```
- 校验与代理行为：
  - `name` 或 `cid` 去除空白后为空，或含 `/`、`\`、`..` 时返回 `400 VALIDATION_ERROR`；`depth` 缺省或 `< 1` 自动补 `10`，`> 10` 截断为 `10`。
  - 代理调用 Ark `POST /api/v1/organizer/targets`（`{"name": req.Name, "kind": "cloud", "target": req.CID, "depth": depth}`）；Ark 不可达返回 `502 ARK_UNREACHABLE`。
- Response `201 Created`：
  ```json
  {
    "item": {
      "id": "ot_123456",
      "target_key": "custom:ot_123456",
      "name": "老片合集",
      "kind": "cloud",
      "cid": "31234567890",
      "depth": 10,
      "source": "organizer_target",
      "deletable": true
    }
  }
  ```

#### 2) 删除自定义常用目录：`DELETE /api/v1/targets/{id}`
- 路径参数 `{id}`：支持裸 `ot_xxx` 或 `custom:ot_xxx`（后端自动剥离 `custom:` 前缀）。
- 安全边界：若 `{id}` 为空或带 `sys:` / `src:` 前缀（系统内置或来源目录），拒绝删除并返回 `400 VALIDATION_ERROR`。
- 代理调用 Ark `DELETE /api/v1/organizer/targets/{clean_id}`：Ark 返回 `404` 时映射为 `404 NOT_FOUND`；Ark 不可达返回 `502 ARK_UNREACHABLE`；成功返回 `200 {"deleted": true}`。

### 12.3 前端极简「管理常用目录」交互规范（美工）
- 在 **新建扫描弹窗**、**定时任务弹窗**、**AI 提示词与导入（目录 CID 采样）** 3 处目标下拉框旁放置紧凑按钮 **`+ 管理常用目录`**（平时不展开，不增加页面信息密度）。
- 弹窗包含精简上下两块：
  1. **添加表单**：名称 + 115 目录 CID + 深度（默认 10）+「添加」按钮；
  2. **已有目录列表**：列出当前 `GET /api/v1/targets` 项，仅 `deletable=true` 的自定义目录显示「删除」按钮，其余系统目录标「内置」不可删。
- 新增或删除成功后自动重新拉取 `GET /api/v1/targets` 并同步刷新 3 处目标下拉框；新增后在当前触发弹窗中自动选中新目录。

---

## 13. V1.6 迭代增量契约（Ark 外部监控来源日期折叠 + 全站高质感分段 UI 升级）

> 严格保持 AC-01（Ark Go 后端零侵入），全面消除“平铺堆砌 + 原生方框”廉价感。

### 13.1 后端增量：只读代理 Ark 监控来源 `GET /api/v1/ark-sources`
- 路由：`GET /api/v1/ark-sources`（受 `withAuth` 保护）
- 行为：只读调用 Ark `GET /api/v1/sources`，解析每条来源的 `config_json`（云端取 `cid`，本地取 `path`），映射为前端可直接展示的 `ArkSourceOption[]`；Ark 不可达返回 `502 ARK_UNREACHABLE`。
- Response `200`：
  ```json
  {
    "items": [
      {
        "id": "src_12345",
        "name": "外部电影盘",
        "type": "cloud",
        "detail": "31234567890",
        "enabled": true
      },
      {
        "id": "src_67890",
        "name": "NAS本地挂载",
        "type": "local",
        "detail": "/data/extra",
        "enabled": true
      }
    ]
  }
  ```
- `ArkSourceOption` JSON Schema：
  - `id`: `string`（对应 `OrganizerConfig.extra_source_ids` 元素）
  - `name`: `string`
  - `type`: `enum ["cloud", "local"]`
  - `detail`: `string`（云端 CID 或本地路径）
  - `enabled`: `boolean`
- **联调校准**：`GET/PUT /api/v1/ark-date-archive/config` 严格透传 `extra_source_ids: string[]` 与 Ark 原生 `retention_mode: "days" | "current_month"`（前端下拉项值对齐 `days` 与 `current_month`）。

### 13.2 全站信息架构重构：平铺全面收拢为分段切换（美工）
排查全部页面，将上下硬堆叠的平铺区块统一收拢为 **Segmented Pill 分段切换**，单屏聚焦单一任务：
1. **「定时归档」页**：顶部 Segmented Pill 切换 **`内容定时归档`** | **`Ark 日期折叠`**（同一时间仅显示当前选中的面板）。
   - 「Ark 日期折叠」面板集成外部监控来源区：拉取 `GET /api/v1/ark-sources`，渲染为可点击切换的 **Selectable Chip 胶囊芯片**（展示名称、`云端/本地` 小标签及 `detail`），选中态与 `extra_source_ids` 双向同步保存。
2. **「规则词库 → AI 提示词与导入」子 Tab**：拆为两步 Segmented Pill 切换 **`① 生成提示词`** | **`② 导入 AI JSON`**（不再把两个大文本框上下平铺）；「① 生成提示词」中将来源类型（`目录 CID 采样` / `当前方案待确认项` / `仅当前规则`）做成简洁下拉或行内单选，避免两层 Pill 堆叠。
3. **「执行历史与审计」页**：顶部 Segmented Pill 切换 **`执行批次`**（运行记录、日志与安全回滚） | **`回收站审计`**（按批次筛选查看 `run_trash_audit` 列表与 CSV 导出）。
4. **「方案总览与安全执行」页**：顶部保留一行紧凑执行主栏（方案名 + 文件数 | 预演状态 + 预演/执行按钮 + 折叠执行参数），主体用 Segmented Pill 切换 **`分类概览`**（4 数字 KPI + 动态分类卡） | **`方案明细 (N)`**（点击分类卡自动切至「方案明细」并套用该分类筛选）。

### 13.3 视觉质感全面升级规范（高质感现代控制台，美工）
1. **Segmented Pill 切换器**：全站子导航与分段切换统一采用凹槽底轨（`--surface-sunken`）+ 浮起选中滑块（`--surface-elevated` + 轻阴影 + `150ms` 过渡），取代细灰框平铺按钮。
2. **滑动 Toggle Switch & Selectable Chip 取代原生方框**：
   - 全站布尔配置开关（`自动折叠`、`清理空目录`、`云端`、`本地`、`强制重扫`、`搬空旧日期壳自动清理`、`刷新 Ark 快照`、`回写 SHA1 黑名单`、`应用后同步重算` 等）全部改用精致的 **滑动 Toggle Switch**（`<input type="checkbox" role="switch">` + 纯 CSS 滑轨，保留键盘焦点态）；
   - 多选项（`离线 / 输出 / 原包`、外部监控来源 `extra_source_ids`）全部改用 **Selectable Chip 胶囊芯片**（选中态高亮边框 + 柔和主题底色 + SVG 勾选标），彻底消除表单中廉价的原生浏览器小方框；仅数据列表多选保留定制样式复选框。
3. **表面层级、日间画布与排班质感**：
   - 确立三层表面色阶：画布底（日间冷灰 `#F1F5F9` / 夜间 `#0B1120`）→ 浮起卡片面（日间纯白 `#FFFFFF` + 微阴影 / 夜间 `#131C2E`）→ 凹槽控件面（日间 `#E2E8F0/60` / 夜间 `#0F172A`），彻底消除日间“白底细灰框”单薄感；
   - 严格保持 `38px` 控件等高对齐（横平竖直）、多列文本域顶底齐平、数字等宽 `tabular-nums`、圆角阶梯（卡片 `12px`、控件 `8px`、胶囊 `999px`）、全站零 Emoji（纯 SVG）与 375px~1440px 无横向溢出。






