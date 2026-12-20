# ASU-Go API 兼容与扩展规范

本文档定义 ASU-Go 的 HTTP 接口规范，分为两大板块：
1. **客户端兼容 API**：严格遵循 OpenWrt 官方 ASU 协议，确保 LuCI、owut、Firmware Selector 无缝对接。
2. **管理与可观测性 API**：ASU-Go 新增的管理后台与流式监控接口。

---

## 1. 客户端兼容 API (OpenWrt Standard)

### 多发行版与路径前缀

原版 ASU 是单发行版实例。ASU-Go 可同时启用多个发行版，公开 API 同时挂载于 `/` 与 `/{distro}/`：例如 `/openwrt/json/v1/latest.json`、`/immortalwrt/json/v1/latest.json`、`/immortalwrt/api/v1/build`、`/immortalwrt/store/{request_hash}/{file_name}`。

- 无前缀路径使用 `server.default_distro`，默认 `openwrt`；启动时必须存在该发行版的已启用 source，运行中禁用全部对应 source 后无前缀接口返回带清晰原因的 503。
- 前缀来自 sources 表中的已启用 `distribution`，未知或全部禁用的发行版返回 404（包括预检）。发行版标识仅允许小写字母开头及小写字母、数字、`_`、`-`；`admin`、`api`、`json`、`store`、`healthz`、`stats` 为保留词，创建/导入及启动校验会拒绝。
- latest、overview、branches、revision 和所有 `/json/v1/*` 仅使用选定发行版的数据，不跨发行版合并；`/api/v1/latest|overview` 的重定向保留前缀。
- POST build 省略 `distro` 时使用路径发行版或默认发行版；带前缀且显式 `distro` 不一致时返回 400，`detail` 为 `Unsupported distro: ... (path prefix ... does not match body distro)`。无前缀请求仍可显式选择任一启用发行版。显式空值/null 的校验语义不变；请求哈希仍包含 distro，算法不变。
- `bin_dir` 仍为请求 hash、`images[].name` 仍为文件名。owut 使用 `server_url + "/store/" + bin_dir + "/" + image.name`，LuCI 使用同样的拼接；因此保留服务器 URL 的路径前缀即可下载。带前缀与无前缀 `/store/` 指向同一 hash 存储，不做发行版过滤；统计仍为全局。`/admin` 与 `/admin/api` 不镜像、不受影响。

**ImmortalWrt 固件应指向 `/immortalwrt`，不能使用仍默认 OpenWrt 的根 URL。** 客户端示例：

```sh
owut check --server http://host:8000/immortalwrt
uci set attendedsysupgrade.server.url='http://host:8000/immortalwrt'
uci commit attendedsysupgrade
```

LuCI 的 Attended Sysupgrade 页面服务器地址也设为 `http://host:8000/immortalwrt`。若实例只服务 ImmortalWrt，可设置 `server.default_distro: immortalwrt`，让无前缀客户端也使用该发行版；多发行版实例推荐始终显式配置路径前缀。

### 跨域访问（CORS）

下述公开 CORS 策略同样覆盖 `/{distro}/api/`、`/{distro}/json/`、`/{distro}/store/`，不把管理接口作为公开接口处理。

公开 `/api/`、`/json/`、`/store/` 默认返回 `Access-Control-Allow-Origin: *`（不携带凭据），支持 GET、HEAD、POST、OPTIONS，以及 Content-Type、Range、If-Modified-Since、If-None-Match 请求头。浏览器可读取 `X-Imagebuilder-Status`、`X-Queue-Position`、Content-Length、Content-Range、ETag、Last-Modified；预检直接返回 204，缓存 86400 秒。`server.cors.public_origins` 可限制精确来源（回写 Origin 并添加 `Vary: Origin`），或设为 `[]` 关闭；无 Origin 或来源不匹配时不添加 CORS 头。`/admin/api/` 默认仅同源，须在 `server.cors.admin_origins` 配置精确来源（禁止 `*`）才允许携带凭据及 Content-Type、Authorization、X-Requested-With 请求头，预检不经过鉴权；`/admin` 静态页面不受影响。

### 1.1 元数据与概要接口

#### `GET /json/v1/latest.json`
- **说明**：获取当前最新的稳定版与维护版本列表。
- **响应示例**：
  ```json
  {
    "latest": ["24.10.0", "23.05.5"]
  }
  ```

#### `GET /json/v1/overview.json`
- **说明**：返回系统概览，包含各分支（branches）及其所支持的目标架构（targets）和服务器配置。
- **响应示例**：
  ```json
  {
    "latest": ["24.10.0", "23.05.5"],
    "branches": {
      "24.10": {
        "name": "24.10",
        "versions": ["24.10.0"],
        "targets": ["ath79/generic", "mediatek/filogic", "x86/64"]
      }
    },
    "upstream_url": "https://downloads.openwrt.org",
    "server": {
      "version": "1.0.0",
      "allow_defaults": false,
      "max_custom_rootfs_size_mb": 0
    }
  }
  ```

#### `GET /json/v1/branches.json`
- **说明**：以数组形式返回所有支持的分支对象。

#### `GET /api/v1/revision/{version}/{target}/{subtarget}`
- **说明**：获取指定版本与目标的源码修订号（revision code）。
- **响应示例**：
  ```json
  {
    "revision": "r27429-b695d7747e"
  }
  ```

---

### 1.2 固件构建接口

#### `POST /api/v1/build`
- **说明**：提交固件构建请求。若当前请求的镜像已有缓存，直接返回 200 及元数据；若任务正在构建或排队，返回 202；若无缓存或已有任务失败，则重新放入构建队列并返回 202。
- **请求体格式 (JSON)**：
  ```json
  {
    "distro": "openwrt",
    "version": "24.10.0",
    "target": "mediatek/filogic",
    "profile": "glinet_gl-mt3000",
    "packages": ["luci", "luci-app-attendedsysupgrade"],
    "packages_versions": {},
    "diff_packages": true,
    "filesystem": "squashfs",
    "rootfs_size_mb": 0,
    "defaults": "",
    "repositories": {},
    "repositories_keys": [],
    "client": "luci/24.10"
  }
  ```
- **核心计算逻辑 (Request Hash)**：
  - 基于请求的核心参数（`distro`, `version`, `version_code`, `target`, `profile`, `packages`（去 `+` 前缀、去重、排序）, `packages_versions`, `diff_packages`, `filesystem`, `defaults`, `rootfs_size_mb`, `repositories`, `repository_keys`, `repositories_mode`）转为**规范 JSON**（键排序、无多余空白、null 与空值显式区分）后计算 SHA-256，输出 64 位小写十六进制作为 `request_hash`。
  - **不复刻原版 Python 的哈希拼接**（依赖 `str(list)`/`str(dict)` 的 repr）：客户端只把 `request_hash` 当不透明标识使用，且不与原版共享缓存。
  - **服务端默认 rootfs 大小**：请求未指定 `rootfs_size_mb` 且运行时设置 `settings.default_rootfs_size_mb`（首次启动由 `build.default_rootfs_size_mb` 播种）> 0 时，服务端在规范化后、计算 `request_hash` 前填入该值；请求显式指定时永远以请求为准。因此启用默认值会改变相同请求的 `request_hash`。
  - **服务端默认 Boot 分区大小**：`settings.default_kernel_size_mb`（首次由 `build.default_kernel_size_mb` 播种）是服务端构建参数，协议没有对应字段，**不参与** `request_hash`；它只改写构建容器内 ImageBuilder 的 `.config`，修改后只影响新构建，旧缓存产物仍是旧分区布局。
  - **构建修改退出接口（扩展）**：请求可选 `mods` 对象，形如 `{"disabled": ["mirror_cache"]}`，用于按 ID 退出后台启用的构建修改。该字段只在出现时参与规范 JSON 与 `request_hash`；不带它的请求哈希与原版完全一致，官方 ASU 客户端不会发送它。可用 ID 由 `GET /admin/api/mods` 给出，语义见 docs/adr/0007-build-mods.md。
  - **历史包名修正在哈希之后执行**：`internal/pkgchanges` 全量迁移原版规则，在 queue 组装实际构建 Job 时按版本、target、已解析 profile 应用，再由 Runner 计算 `diff_packages`；不改 `jobs.request` 或请求哈希，与原版先哈希、后修正、再差异包的顺序一致。没有 distro 限制；23.05/24.10/25.12 使用原版版本前缀条件，SNAPSHOT 移除仅匹配精确值，语言包阈值保留原版字符串比较。非空 `packages_versions` 的键优先选包，但修正不改其版本约束（旧包版本约束可能无法通过 manifest 校验）。最终响应的 `build_cmd_packages` 是修正后的实际命令包列表。
  - 同哈希重复提交仅复用成功缓存及排队/运行中的任务；已有 `failed` 任务（含超时、取消、中断）不复用，重新校验并在事务内替换旧记录，以原 `request_hash` 入队；并发重复提交只入队一次。不创建 `rp_` 诊断重放任务，也不计失败缓存命中。
  - 排队数达到 `max_pending_jobs`（默认 200）返回 **529**；失败重试同样受容量限制，拒绝时保留旧失败记录。用户 Kill 的任务对外表现为 `failed`（`detail: cancelled`）。
  - 响应码与头沿用原版：排队/运行中 202，成功 200，查询失败任务 500；`X-Imagebuilder-Status`、`X-Queue-Position`。

#### `GET /api/v1/build/{request_hash}` (支持 HEAD)
- **说明**：轮询构建任务进度或获取已完成的构建结果。GET/HEAD 不触发重建：未过期失败任务仍返回 500 及失败信息，只有再次 POST 才重建。
- **响应头规范**：
  - `X-Imagebuilder-Status`: `queued` | `container_setup` | `validate_manifest` | `building_image` | `signing_images` | `done` | `failed`
  - `X-Queue-Position`: 当前在队列中的排队位置（数字文本）
- **状态响应**：
  - **排队中 (HTTP 202)**:
    ```json
    {
      "status": 202,
      "detail": "queued",
      "queue_position": 2,
      "request_hash": "a1b2c3d4..."
    }
    ```
  - **构建中 (HTTP 202)**:
    ```json
    {
      "status": 202,
      "detail": "started",
      "imagebuilder_status": "building_image",
      "request_hash": "a1b2c3d4..."
    }
    ```
  - **构建完成 (HTTP 200)**:
    ```json
    {
      "status": 200,
      "detail": "done",
      "id": "glinet_gl-mt3000",
      "bin_dir": "a1b2c3d4...",
      "images": [
        {
          "name": "openwrt-24.10.0-mediatek-filogic-glinet_gl-mt3000-squashfs-sysupgrade.bin",
          "type": "sysupgrade",
          "sha256": "..."
        }
      ],
      "manifest": {
        "base-files": "1620-r27429",
        "luci": "git-24.321.65432"
      }
    }
    ```
  - **构建失败 (HTTP 500)**:
    ```json
    {
      "status": 500,
      "detail": "Selected packages exceed device storage",
      "stderr": "..."
    }
    ```

---

### 1.3 产物下载接口

#### `GET /store/{request_hash}/{file_name}`
- **说明**：下载编译好的固件、sha256sums、manifest 或 profiles.json。
- **响应头**：
  - `Content-Type: application/octet-stream`
  - `X-Content-Type-Options: nosniff`

---

## 2. ASU-Go 增强管理与实时可观测性 API

### 2.1 实时日志流推送 (SSE)

#### `GET /api/v1/build/{request_hash}/stream`
- **协议**：Server-Sent Events (`text/event-stream`)
- **说明**：建立长连接，实时接收构建容器内部产生的每一行终端输出。若任务已完成，推流发送完已有日志后主动发送 `event: end`。
- **事件格式**：
  ```text
  event: stage
  data: {"stage":"validate_manifest","timestamp":1730000001}

  event: log
  data: {"stream":"stdout","line":"Collecting package metadata..."}

  event: log
  data: {"stream":"stderr","line":"WARNING: Some optional package ignored"}

  event: progress
  data: {"percent":65,"step":"Compiling rootfs"}

  event: finish
  data: {"status":"success","duration_ms":42500}
  ```

---

### 2.2 任务监控与运维管理接口 (`/admin/api`)

#### `GET /admin/api/jobs`、`GET /admin/api/jobs/{id}`
- **列表参数**：`status=all|queued|running|done|failed|finished`，`page` 默认 1，`page_size` 默认 20、最大 200；响应 `{total,items}`，`finished` 包括 done 与 failed。
- **详情**：返回 `id`、`replay_of`、规范化 `request`、`result`、`stages`、`options`、`error`、任务状态和时间戳，不复用公开轮询响应体；按 `purge_at` 而非 `expires_at` 保留。

#### `POST /admin/api/jobs/{id}/cancel`
- **行为**：queued 立即转为 failed；running 取消执行 context 并等待 Runner 完成 Kill/Remove。返回 202，任务公开轮询最终为 HTTP 500、`detail: cancelled`，不新增状态值。已结束返回 409，不存在返回 404。重启接管的任务同样支持取消，取消始终清理容器。

#### `GET /admin/api/tasks`
- **查询参数**：
  - `status`: `all` | `queued` | `running` | `finished` | `failed`
  - `page`: 页码（从 1 开始，默认 1）
  - `page_size`: 每页条数（默认 20）
- **响应示例**：
  ```json
  {
    "total": 128,
    "items": [
      {
        "request_hash": "a1b2c3d4...",
        "version": "24.10.0",
        "target": "mediatek/filogic",
        "profile": "glinet_gl-mt3000",
        "status": "running",
        "stage": "building_image",
        "queued_at": "2026-10-27T02:00:00Z",
        "started_at": "2026-10-27T02:00:02Z",
        "duration_seconds": 45,
        "client": "luci/24.10"
      }
    ]
  }
  ```

#### `GET /admin/api/tasks/{request_hash}`
- **说明**：获取单次构建任务完整详情，包含所有选包列表、执行命令参数、阶段耗时切片和完整 stdout/stderr。

#### `POST /admin/api/tasks/{request_hash}/cancel`
- **说明**：主动终止执行中或排队中的任务，底层立即向容器发送 SIGKILL，并级联清理临时文件与容器实例。

#### `POST /admin/api/tasks/{request_hash}/retry`
- **说明**：清理失败状态并重新将该 Hash 入队进行构建。

#### `POST /admin/api/jobs/{request_hash}/replay`、`POST /admin/api/replay`
- **说明**：诊断重放。前者复用库中已有任务的 `request`；后者直接提交原始 BuildRequest JSON。请求体可选 `options`：`verbose`（默认 true）、`keep_container`（默认 true）、`image_tag`、`pull_policy`。
- **校验**：默认与公开提交相同；仅管理端 `options.skip_limits=true` 可显式绕过 defaults、大小与仓库白名单策略限制，仍保留字段类型/格式与发行流、target、profile 校验。`options` 与原始 BuildRequest 字段在同一 JSON 对象内；从已有任务重放时可提交 `{ "options": {} }` 或空请求体。
- **行为**：创建独立 id（`rp_<ulid>`）的任务，`replay_of` 指向原哈希；不去重、不写公开缓存、不计统计。返回新任务 id，之后用 `GET /admin/api/jobs/{id}`、`.../log?follow=1` 观察。
- **隔离**：直接提交时 `replay_of` 为请求规范哈希；已有任务重放时为来源任务 id。公开 GET/HEAD 始终返回 404；成功诊断产物位于独立 `diagnostics/{id}`，不进入公开 `/store` 命名空间。

#### `DELETE /admin/api/store/{request_hash}`
- **说明**：手动从磁盘删除指定 Hash 的固件产物与日志。

#### `GET /admin/api/system/status`
- **说明**：获取服务器系统健康状况。
- **响应示例**：
  ```json
  {
    "uptime_seconds": 86400,
    "runner": {
      "engine": "podman",
      "engine_version": "5.8.0",
      "socket_path": "/run/user/1000/podman/podman.sock",
      "active_containers": 2,
      "max_concurrency": 4
    },
    "storage": {
      "path": "/data/asu-store",
      "total_bytes": 107374182400,
      "used_bytes": 12884901888,
      "cached_images_count": 34
    }
  }
  ```
