# 数据模型 (Data Model)

SQLite（`modernc.org/sqlite`，WAL）。只有 `asu serve` 进程打开数据库（见 ADR 0004）。迁移用 goose，文件内嵌。字段名一律小写 snake_case。

关系：`jobs.source_id → sources.id`（N:1，可空，`ON DELETE SET NULL`）；`admin_api_tokens.user_id → admin_users.id`（`ON DELETE CASCADE`）。`stat_counters`、`kv` 无外键。

## sources（发行流目录，见 ADR 0002）

| 列 | 类型 | 说明 |
| --- | --- | --- |
| id | INTEGER PK | |
| distribution | TEXT | openwrt / immortalwrt / 自定义 |
| branch | TEXT | 如 23.05、24.10、SNAPSHOT；`branches.json` 用 GROUP BY 生成，不单独建表 |
| version | TEXT | UNIQUE(distribution, version) |
| channel | TEXT NULL | upcoming / stable / oldstable |
| upstream_url | TEXT | |
| image | TEXT | 镜像基名 |
| tag_template | TEXT | 如 `{target}-v{version}` |
| package_manager | TEXT | opkg / apk |
| origin | TEXT | upstream / local |
| rolling | BOOL | 滚动 tag，定期复查镜像 |
| enabled | BOOL | |
| overrides | JSON | 被本地修改过的字段名数组，同步时跳过 |
| targets | JSON | `.targets.json` 内容，同步时整块替换 |
| synced_at | TIMESTAMP | |

## jobs（任务与构建结果）

| 列 | 类型 | 说明 |
| --- | --- | --- |
| request_hash | TEXT PK | 普通任务为 64 位 hex；重放任务为 `rp_<ulid>` |
| replay_of | TEXT NULL | 重放来源的 request_hash |
| source_id | INTEGER NULL FK | → sources.id |
| version, target, profile | TEXT | 与 `request` 重复的冗余列，用于筛选与统计，加索引 |
| status | TEXT | queued / running / done / failed |
| stage | TEXT NULL | init / container_setup / validate_revision / validate_manifest / building_image |
| enqueued_at, started_at, finished_at | TIMESTAMP | |
| expires_at | TIMESTAMP | 对客户端公开可见的截止时间（TTL 规则见 build-api spec） |
| purge_at | TIMESTAMP | 管理端保留与物理删除时间（`diagnostics.retention`，默认 7d） |
| detail | TEXT | 失败原因 / `cancelled` / `interrupted` |
| error | TEXT | stderr 尾部 |
| client | TEXT NULL | |
| request | JSON | 完整规范化 BuildRequest（含 packages 数组），重放的数据来源 |
| result | JSON | images、manifest、build_cmd_packages 等，随上游 profiles.json 变化，不拆列 |
| handle | JSON | 运行时不透明句柄 `{driver, id}` |
| stages | JSON | `[{name, at}]` 阶段时间线 |
| options | JSON | 重放选项（verbose、keep_container、镜像 tag 覆盖、pull_policy） |

普通任务再次提交时，`done`（未过期）、`queued`、`running` 仍复用；`failed`（包括超时、取消、中断）在重新验证与队列容量检查通过后，由事务内同主键删除/插入替换为全新 `queued` 记录，清空旧状态、handle、结果及阶段时间戳。并发提交在队列锁与事务内复查，只入队一次。拒绝入队不删除旧失败记录；GET/HEAD 只读失败结果，不触发替换。`rp_<ulid>` 诊断重放仍独立，不参与此去重逻辑。

替换不新增独立日志路径：已有同 hash 日志继续受任务记录管理，新执行由 Hub.Begin 覆写；若未执行，Cleaner 仍按该记录的 `purge_at` 清理，避免产生无归属日志。旧容器由 Scavenger 按 managed-by 标签、活跃状态及既有 TTL/数量限制回收，不依赖已替换记录的 handle。

## stat_counters（统计计数）

PK(day, metric, dim)；`value INTEGER`。

- `metric`：`requests` / `cache_hits` / `failures` / `package`。
- `dim`：版本或分支；`metric=package` 时为包名。热门包靠这里，因为 jobs 按 TTL 回收后无法回溯 30 天。
- 重放任务不计入统计。

## kv（杂项状态）

`key TEXT PK`，`value JSON`。运行期动态配置以注册表键名保存（如 `queue.job_timeout`、`server.default_distro`、`runner.mirrors`），由 `internal/settings` 定义类型、默认值与校验，后台设置页直接编辑；`config.imported_at` 记录一次性 YAML 导入标记。旧键 `settings.job_timeout`、`config.overlay` 仅为迁移兼容保留。

## admin_users 与 admin_api_tokens（管理认证）

`admin_users`（迁移 00002）：`id`、`name` UNIQUE、`password_hash`、`role`、`disabled`、`created_at`；首个用户可由 OOBE 页面创建，YAML `admin.users` 只在表为空时导入。

`admin_api_tokens`（迁移 00003）：

| 列 | 类型 | 说明 |
| --- | --- | --- |
| id | TEXT PK | |
| user_id | TEXT FK | → admin_users.id，CASCADE |
| name | TEXT | 用户可见的用途名 |
| token_hash | TEXT UNIQUE | SHA-256 hex，明文只在创建时返回一次 |
| token_prefix | TEXT | 明文前缀，便于识别 |
| created_at | TIMESTAMP | |
| last_used_at | TIMESTAMP NULL | Bearer 认证成功时更新 |
| expires_at | TIMESTAMP NULL | 过期后拒绝 |
| revoked_at | TIMESTAMP NULL | 撤销后拒绝 |

## 刻意不建表

| 可能的表 | 处理 |
| --- | --- |
| branches | `sources.branch` 列 |
| targets / profiles | targets 放 JSON；profiles.json 与包索引走磁盘缓存 |
| metadata_cache | 缓存文件旁 `.meta.json`（ETag、Last-Modified、fetched_at） |
| job_packages | `jobs.request` JSON，用 `json_each` |
| job_stages / job_events | `jobs.stages` JSON |
| sessions | 签名 cookie，不落库 |
| 构建日志 | 磁盘 `.log` 文件，路径由 id 推出 |

## 诊断重放

- 入口：`POST /admin/api/jobs/{hash}/replay`、`POST /admin/api/replay`（直接提交原始 BuildRequest JSON）；CLI `asu replay <hash>`、`asu replay -f request.json`。
- 重放任务有独立 id，不参与去重、不写公开缓存、不计统计，`replay_of` 指向原任务。
- 默认诊断模式：`verbose=true`；失败时保留容器（label 标记）；可覆盖镜像 tag 或 `pull_policy=always`。
- 保留容器：`diagnostics.keep_container_ttl` 默认 1h，`diagnostics.max_kept` 默认 3，超出删最旧；由 Scavenger 回收。
- 失败记录对客户端只在 `expires_at` 前可见（沿用原版 1h），管理端保留到 `purge_at`。
