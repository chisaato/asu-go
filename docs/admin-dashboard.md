# Web 管理后台与任务运维规范 (Admin Dashboard)

本文档定义 ASU-Go 内置管理控制台（Web Admin Dashboard）的设计方案。后台直接集成在单一 Go 二进制内，访问 `http://<server-ip>:8000/admin` 即可直达。

> 前端页面、组件与接口契约的实现规格见 [admin-ui.md](admin-ui.md)。

---

## 1. 核心定位与设计目标

原版 ASU 仅有公开的只读统计图（`/stats`），完全缺失运维调度管理能力。ASU-Go 管理后台定位为一个**轻量、高效、开箱即用的固件构建与调度管理中心**，主要满足：
1. **实时可视**：像 GitHub Actions / GitLab CI 一样，毫秒级看到当前任务的实时执行日志与分步进度。
2. **可控运维**：对卡死、异常、过期的任务进行介入（取消、重试、清理孤儿容器）。
3. **存储自治**：清晰掌控构建产物对磁盘的消耗，并提供直观的手动或自动化清理策略。
4. **在线调试**：提供可视化测试页面，管理员无需手机或 LuCI 即可直接在线配置参数并发起构建验证。

---

## 2. 界面与交互布局设计

```text
+-----------------------------------------------------------------------------------------+
| [ASU-Go]  | 仪表盘 (Dashboard) | 任务列表 (Tasks) | 存储管理 (Storage) | 手动构建 (Build) |
+-----------------------------------------------------------------------------------------+
| [系统状态概览]                                                                           |
| 并发构建槽位: [ 2 / 4 活跃 ]    排队中: [ 1 ]    今日构建: 48 次 (成功率 98%)   磁盘: 12.4G/100G  |
+-----------------------------------------------------------------------------------------+
| [当前运行中的构建任务 (Active Builds)]                                                    |
|                                                                                         |
| 1. glinet_gl-mt3000 (24.10.0 - mediatek/filogic)                         [终止构建 Kill] |
|    阶段: [=====>        ] 60% - 正在生成 Rootfs 镜像 (耗时: 1分22秒)    [打开实时控制台]  |
|                                                                                         |
| 2. x86_64_generic (23.05.5 - x86/64)                                     [终止构建 Kill] |
|    阶段: [=>            ] 20% - 校验依赖 manifest (耗时: 15秒)          [打开实时控制台]  |
+-----------------------------------------------------------------------------------------+
| [实时终端抽屉 (Live Terminal Drawer) - 点击展开]                                         |
| +-------------------------------------------------------------------------------------+ |
| | [2026-10-27 02:40:01] make[1] -C target/linux/compile                             | |
| | [2026-10-27 02:40:04] Image signing key found. Invoking fwtool / usign...           | |
| | [2026-10-27 02:40:07] [SUCCESS] Target image: openwrt-24.10.0-sysupgrade.bin        | |
| | (控制台随日志输出自动平滑滚动，支持 ANSI 颜色高亮与日志一键导出)                   | |
| +-------------------------------------------------------------------------------------+ |
+-----------------------------------------------------------------------------------------+
```

---

## 3. 功能模块详细说明

### 3.1 仪表盘与运行中任务 (Dashboard & Active Tasks)
- **集群与引擎状态**：
  - 显示当前绑定的容器运行时类型（Podman 或 Docker）与版本。
  - 显示 Socket 连接延迟与活跃容器数。
- **活跃任务卡片**：
  - 展示正在构建任务的设备型号、版本、客户端来源（如 `owut/1.2`、`luci/24.10`）。
  - **进度条指示器**：根据 Runner 探测到的阶段（`Init` -> `Manifest` -> `Compiling` -> `Signing` -> `Done`）动态展示进度。
  - **一键终止 (Abort/Kill)**：对任何卡滞任务，管理员点击后调用后台 `/admin/api/tasks/{hash}/cancel`，立即中止构建并释放 Worker 槽位。

### 3.2 任务详情与实时终端 (Live Log Terminal)
- **技术实现**：
  - 前端采用轻量终端模拟组件（支持 ANSI 16 色与粗体语法高亮）。
  - 连接底层 `/api/v1/build/{request_hash}/stream` SSE 接口。
  - 具备 **自动滚动锁定（Follow Log）** 功能：用户向上滚动查阅历史日志时停止自动滚动，滚动到底部时自动恢复实时跟随。
- **构建元数据抽屉**：
  - 展示请求的原始 JSON 参数。
  - 展示从 Makefile 解析出的 Default Packages 与用户额外增加/剔除的 Packages 差集。
  - 展示构建产物清单（文件名、下载链接、文件大小、SHA256 校验和）。

### 3.3 任务历史列表与审计 (Task History)
- **历史归档**：
  - 记录所有排队、完成、失败的任务。
  - 支持按状态过滤（`All`、`Running`、`Success`、`Failed`）。
  - 针对历史失败的任务，点击可直接查看当时的完整 stderr 与截获的上下文日志，定位是“包冲突”、“存储超限”还是“网络拉取超时”。
- **重新构建 (Retry)**：
  - 遇到临时网络失败的任务，支持管理员点击“重试”，无需客户端重新发起请求。

### 3.4 存储与磁盘缓存管理 (Storage Management)
- **存储概览**：
  - 本地产物目录（`/store`）容量展示。
  - 统计当前缓存的不同版本固件总数量。
- **生命周期策略 (TTL Policy)**：
  - 在界面直观展示和调整自动清理规则（如：正式版固件保留 7 天，SNAPSHOT 固件保留 24 小时，失败任务记录保留 2 小时）。
- **手动清理操作**：
  - 支持勾选删除指定任务产物。
  - 提供“一键清理过期产物”与“一键清理构建失败残留”按钮。

### 3.5 手动固件在线构建器 (Visual Builder Tester)
- 为管理员自检和测试提供便利：
  - 级联下拉框：从元数据引擎直接读取当前支持的 `Distribution` -> `Branch/Version` -> `Target` -> `Profile`。
  - 软件包选择器：输入软件包关键词（如 `luci-theme-argon`），支持添加自定义仓库源（Custom Repositories）与公钥。
  - 点击“立即构建”，自动打开终端弹窗展示构建全过程。

### 3.6 运行时可调设置 (Runtime Settings)
- 动态配置统一存放在 SQLite `kv` 表，键名即注册表键（如 `queue.job_timeout`、`build.default_rootfs_size_mb`），类型、默认值与校验由 `internal/settings` 注册表定义。修改后按使用点读取：构建参数在每次构建时生效，OIDC 在每次登录请求时生效。超出 `queue.job_timeout` 的构建会被终止并标记超时，每次构建的“作业开始”日志带有实际生效的 `job_timeout` 字段。
- **注册表 API**（设置页使用）：
  - `GET /admin/api/settings/registry/schema` 返回 `{"sections":[{"id","title","fields":[{"key","label","description","kind","default","options","min","max","unit","stage","secret"}]}]}`；`kind` 为 `string/int/float/bool/duration/string_list/mirror_list`，`stage` 为 `immediate/next_build/restart`。
  - `GET /admin/api/settings/registry/values` 返回 `{"revision","values","effective","defaults","secrets_set","invalid"}`；时长一律是 Go duration 字符串，secret 字段不回显，只报告是否已设置。
  - `PUT /admin/api/settings/registry/values` 请求体 `{"values":{...},"reset":["key"],"revision":"..."}`：逐键校验类型与取值；`revision` 与当前不一致时返回 409 并附带最新状态，避免多标签页互相覆盖。
  - `GET /admin/api/settings/registry/startup` 返回只读的启动期配置（监听地址、数据目录、驱动、日志、会话密钥是否设置等），需编辑 YAML 并重启。
- **仓库镜像模板**：设置页的镜像列表提供已验证的国内镜像模板（中科大、清华 TUNA、上海交大、北外、南大、腾讯云、华为云、CERNET），选择后填入具体的 from/to 前缀；模板只负责填值，保存的仍是具体的路径替换规则。
- **构建修改 (Mods)**：`GET /admin/api/mods` 列出内置修改及开关；`PUT /admin/api/mods/{id}` 请求体 `{"enabled":false}` 单独开关；`POST /admin/api/mods/preview` 是 dry run，请求体为一次假设的构建请求（`distro`、`version`、`target`、`profile`、`packages`、`filesystem`、`kernel_size_mb`、`mods_disabled`），返回 `applied`/`skipped` 及汇总效果，不执行构建。开关存放在 kv 的 `mods.<id>.enabled`，见 docs/adr/0007-build-mods.md。
- **API Token**：`GET/POST /admin/api/tokens`、`DELETE /admin/api/tokens/{id}` 管理当前账号的 Bearer Token（`asu_` 前缀，明文只在创建时返回一次，库中只存 SHA-256），见 docs/data-model.md。
- **单次覆盖**：任务列表的“重试”与“诊断重放”对话框可填写 `job_timeout`（Go duration，留空用全局值），一并支持 `verbose`、`keep_container`、`image_tag`、`pull_policy`、`skip_limits`。该值随重放任务存入 `jobs.options`，优先级高于全局设置；公开构建 API 不提供此参数（与原版 ASU 协议保持一致）。
- **一次性导入**：`asu config import` 把 YAML 显式值、旧 `config.overlay` 与旧 `settings.job_timeout` 合并写入 `kv`（优先级 job_timeout > overlay > YAML），写入前用 `VACUUM INTO` 备份；`asu config export` 反向输出掩码后的 YAML。旧端点 `/settings/config`、`/settings/overlay`、`/settings/job-timeout`、`/settings/build-defaults` 已移除。

---

## 4. 前端工程与嵌入式分发

为了实现真正的单二进制交付：
1. **轻量技术栈**：采用 Bun + Nuxt 4（SPA 模式，`ssr: false`）+ Nuxt UI v4（Tailwind CSS v4），详见 [tech-stack.md](tech-stack.md)。
2. **嵌入式编译**：
   前端经 `nuxt generate` 编译后产物输出至 `web/dist`，Go 通过 `//go:embed all:dist` 嵌入可执行文件。
3. **免额外代理**：
    Go API 服务同时作为静态文件文件服务器，内置 HTTP 路由直接接管 `/admin` 路径，无需用户再额外部署 Nginx 或 Caddy 处理前端路由。

## 5. 管理认证

- `admin.users` 配置账号（`name`、bcrypt `password_hash`）；`printf '%s\n' '密码' | asu admin hash-password` 生成哈希。密码最长 72 字节，不通过命令行参数传密码；终端直接输入会回显，建议通过安全的 stdin 管道输入。该字段仅作为首次引导导入 `admin_users` 表；用户在 SQLite 中创建后即可从 YAML 移除。
- **OOBE**：`admin_users` 表为空时，`GET /admin/api/auth/setup` 返回 `{"setup_required":true}`，`/auth/config` 也带该字段；`POST /admin/api/auth/setup` 接收 `{"name":"...","password":"..."}`（密码至少 8 位）创建首个管理员，之后自动关闭并返回 409。前端检测到 `setup_required` 会跳转到 `/setup` 引导页。这是唯一无需认证的管理写入端点。
- `POST /admin/api/login` 接收 JSON `{"name":"admin","password":"..."}`；成功返回 `{"name":"admin"}` 并设置签名 cookie（HttpOnly、SameSite=Lax、Path=/admin；直接 HTTPS 时带 Secure）。生产环境必须使用 HTTPS；反向代理必须保证外部 HTTPS，后端不信任客户端转发头。
- `GET /admin/api/me` 返回当前用户名；Bearer 认证返回 `{"name":"api_token"}`。`POST /admin/api/logout` 清除浏览器 cookie，返回 204。无状态签名会话不提供服务端撤销；已复制的 cookie 在过期前仍有效。轮换密钥可统一失效所有会话。
- `admin.session_ttl` 默认 24h；`admin.session_secret` 应设为高熵随机长字符串。为空时每次启动生成随机密钥并警告，重启后会话失效。
- 所有管理 API（登录除外）接受 cookie **或** Bearer `admin.api_token`；空 token 仅禁用 Bearer 路径。两种凭据均无效时返回 401，不再返回 503。公开 `/api/v1`、`/json/v1`、`/store` 不受管理认证影响。
- **CSRF**：cookie 认证的非 GET/HEAD/OPTIONS 请求必须带 `X-Requested-With: asu-admin`，否则 403；Bearer 请求不要求此头。管理接口不得开放跨域 CORS。登录接口无需该头。
- 登录失败信息统一；直连 IP + 用户名每 5 分钟最多 5 次尝试（并发请求也计数，成功清除计数），超限返回 429 与 `Retry-After: 300`。内存表最多 10000 项，窗口惰性清理；不信任 `X-Forwarded-For`，代理部署时同一用户名的请求共享代理 IP 限额。
