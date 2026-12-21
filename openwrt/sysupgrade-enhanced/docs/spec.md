# sysupgrade-enhanced 设计稿 (v0)

- 状态：讨论稿，未实现
- 日期：2026-12-20
- 目标平台：OpenWrt 25.12（apk）起步；源码兼容到 23.05（opkg），不再支持更早版本
- 中文名：增强型自定义升级

## 1. 背景与目标

现有的升级备份机制有几个长期痛点：

1. 备份大小不可控：`/boot` 只有 32M（当前空闲 23.6M），而 OpenClash 的 keep.d 曾把备份撑到 26.3MB，升级会失败或截断。
2. 过滤手段是改 `keep.d`：这些文件归软件包所有，包升级会被恢复，等于和上游打架。
3. 没有可见性：用户看不到"这次备份会包含什么、多大、去哪"。
4. 备份位置写死：`platform_copy_config` 固定写第 1 分区（`/boot`）。
5. 失败是静默的：`cp` 的退出码不被检查，升级照常重启，配置丢了也没人知道。

目标：

- G1 过滤：用户可配置 include / exclude / 单文件大小上限，不需要修改任何包的 keep.d。
- G2 可见性：dry run 预览最终清单、被排除项及原因、总大小与目标剩余空间。
- G3 目的地：备份可写到用户选择的持久卷（按 UUID 识别，`/data` 或 USB 同等对待），`/boot` 始终保留一份兜底。
- G4 保留：多副本、钉住、清理界面。
- G5 兼容：25.12（apk）与 23.05/24.10（opkg）；无 initramfs 与 initramfs 启动模式都能安全降级。

非目标：

- 不改内核。
- 不管理构建参数（rootfs/boot 分区大小属于 asu-go 侧的另一份 spec）。
- 不做备份加密（留作以后）。
- 不支持 23.05 之前的版本。

## 2. 已核实的系统事实（ImmortalWrt 24.10.6, x86/64）

- `/sbin/sysupgrade:8`：`CONF_TAR=/tmp/sysupgrade.tgz`。
- `/lib/upgrade/common.sh:3`：`BACKUP_FILE=sysupgrade.tgz`；`:38` `run_hooks`。
- `/sbin/sysupgrade:232-234,258`：备份清单由 `run_hooks "$CONFFILES" $sysupgrade_init_conffiles` 生成。
- `/lib/upgrade/luci-add-conffiles.sh:26`：通过追加函数名注册 hook 的现成先例。
- `/lib/functions.sh:405-411`：`include()` 按 `ls` 顺序 source `/lib/upgrade/*.sh`。
- `/etc/preinit`：按 glob 顺序 source `/lib/preinit/*`，hook 按注册顺序执行。
- `/lib/preinit/79_move_config`：`preinit_mount_root` hook，把 `/boot/$BACKUP_FILE` 移到 `/`。
- `/lib/preinit/80_mount_root:39-43`：先跑 hook，再解包 `/sysupgrade.tgz`（恢复在移动之后）。
- `/lib/upgrade/platform.sh:39-48`：`platform_copy_config` 挂第 1 分区并 `cp`（无错误检查）。
- `/lib/upgrade/stage2`：`switch_to_ramfs` 复制 `/lib/upgrade/*.sh` 与工具进 ramfs，并把 `/tmp` move 进 ramfs。
- 启动链：这台机器当前为无 initramfs、内核直接挂 ext4 root（dmesg 无 initramfs 解包记录），preinit 脚本来自 rootfs。
- 存储：`/data` 在独立 SATA 盘 `/dev/sda`（ext4，UUID `889f3973-5a54-4aa8-8d2e-3af58ba5a95e`）；ahci/sd_mod/ext4 内建；sda 约 3.6s 就绪，preinit 约 8.8s 才执行。
- 当前备份实测：174449 字节，182 个文件。

### 其他目标的升级模型（BPI-R4 核对，aarch64 / ImmortalWrt 25.12.2）

- `/rom` 是 `/dev/fit0` 上的 squashfs（约 143M/146M），`/overlay` 是 `/dev/fitrw` 上的 f2fs，两者合计约等于 eMMC p7；UBI 里的约 122MB 只放 kernel/fip。
- 升级由 `/lib/upgrade/fit.sh`、`/lib/upgrade/emmc.sh` 完成：写入新 FIT 载荷后，`emmc_copy_config` 用 `dd` 把配置备份写到镜像结束位置之后的空闲空间；重启后 preinit 的 `80_mount_root` 找到 `/sysupgrade.tgz` 并解包恢复。
- `fitrw` 的大小随 FIT 载荷变化；f2fs 不能缩小，新镜像变大时 overlay 实际是按新大小重新初始化，数据靠 tgz 恢复，而不是文件系统原样保留。
- SD 卡镜像的 p7 默认只有约 300MB，其余空间靠用户扩容脚本（extroot 思路）撑大。

对设计的含义：

- 不能假设 overlay 跨升级保留；备份必须是"可重复读取的独立持久位置"，恢复路径必须在 preinit 早期。
- `/sysupgrade.tgz` 已经存在（由 dd 写入）时，读端应把它视为主副本、外置副本只做清理或兜底。
- 身份校验按文件系统类型实现：ext4 / f2fs 读超级块 UUID，squashfs 读只读超级块的 md5；无法识别时保留 stock 路径。
- FIT 载荷变大后镜像尾部可用空间变小，这正是外置副本存在的理由。
- 身份校验已在真机验证：x86 的 ext4 UUID 与 blkid 一致；BPI-R4 的 f2fs UUID 与 blkid 一致；squashfs 没有 UUID，用只读超级块的 md5（实测 `c58516007d4a1c2350c523728ec189a5`，超级块只读所以稳定）。

### 跨版本核实（v23.05.5 / openwrt-24.10 / openwrt-25.12 源码）

上述接缝在三个版本中机制、运行时路径与执行顺序一致，可依赖到 23.05：

- `sysupgrade_init_conffiles` 在 `include /lib/upgrade` **之前**赋值，hook 追加方式三版本相同（23.05.5 `sysupgrade:209-234`；24.10 `:232-258`；25.12 `:245-271`）。
- `include()` 按 `ls` 排序（`lib/functions.sh:310-316` / `:405-411` / `:415-421`）。
- `/etc/preinit` 三版本逐字相同；`80_mount_root` 均为先跑 `preinit_mount_root` 再解包。
- x86 的 `79_move_config` 与 `platform_copy_config` 三版本逐字相同。

源码路径更正（实际位置）：

- `79_move_config` 在 `target/linux/x86/base-files/lib/preinit/79_move_config`（target 相关，不在 `package/base-files`）。
- `luci-add-conffiles.sh` 在 openwrt/luci 仓库的 `libs/luci-lib-nixio/root/lib/upgrade/`。

实现约束（跨版本差异带来的）：

- 不要依赖 `BOOTDEV_MAJOR/BOOTDEV_MINOR`：25.12 改为 `DISKSEQ`/`PARTN`。
- 不要假设备份 tar 内是绝对路径：23.05 是绝对路径，24.10+ 是相对路径且含额外成员。
- 不要引用会被改名的内部函数（`add_conffiles` / `build_list_of_backup_config_files`），只追加自己的函数名。

## 3. 组件与文件布局

仓库内位于 `openwrt/sysupgrade-enhanced/`：

```
README.md / AGENTS.md / docs/spec.md
scripts/build-sdk.sh                    # 官方 SDK 构建（只构建，不安装）
luci-app-sysupgrade-enhanced/
├── Makefile
├── htdocs/luci-static/resources/view/sysupgrade-enhanced/configuration.js
└── root/
    ├── etc/config/sysupgrade-enhanced          # UCI 配置（conffile）
    ├── etc/init.d/sysupgrade-enhanced          # 开机：清理历史副本
    ├── lib/preinit/95-sysupgrade-enhanced      # 读端：在 stock 79_move_config 之后
    ├── lib/upgrade/zz-sysupgrade-enhanced.sh   # 过滤 hook + platform_pre_upgrade 写端
    ├── lib/upgrade/keep.d/sysupgrade-enhanced  # 让 UCI 配置进备份
    ├── usr/libexec/sysupgrade-enhanced/
    │   ├── common.sh                          # 共享库（卷探测、戳记、恢复、清理）
    │   ├── preview.sh                         # dry run
    │   └── fetch-image.sh                     # ASU 镜像下载 + sha256 校验
    └── usr/share/
        ├── luci/menu.d/luci-app-sysupgrade-enhanced.json
        └── rpcd/acl.d/luci-app-sysupgrade-enhanced.json
```

设计原则：upstream 文件一行不改。所有逻辑放在自己的文件里，靠官方 hook/加载顺序接入。

## 4. 备份过滤

- 运行点：sysupgrade 的 `sysupgrade_init_conffiles` hook（对 `sysupgrade -b`、`-l` 和 attended upgrade 路径都生效）。
- 输入：`/tmp/sysupgrade.conffiles`（绝对路径清单，由 sysupgrade 在 hook 后统一去掉前导 `/`）。
- 规则模型（有序）：
  - `exclude` 路径 glob
  - `include` 路径 glob（用于在排除规则下重新放行）
  - `max_size`：单文件超过阈值必须显式放行
  - `mode`：`default`（全量再排除）或 `whitelist`（只备份列出的路径）
- 语义：exclude 优先；规则按顺序匹配；报告记录命中的规则。
- 配置示意：

```uci
config rule 'geoip'
	option type 'exclude'
	list path '/etc/openclash/*.dat'
	list path '/etc/openclash/GeoIP.dat'

config rule 'bigfile'
	option type 'max_size'
	option size_mb '4'

config settings 'settings'
	option mode 'default'
	option report '/tmp/sysupgrade-enhanced-report'
```

## 5. Dry run

- `sysupgrade -l`（`/sbin/sysupgrade:314-316`）走同一套 hook，只列清单不打包，因此预览与真实备份必然一致。
- 过滤函数在预览模式下把 `规则 -> 路径 -> 大小` 写入报告文件（由环境变量开关，正常升级不产生）。
- LuCI 展示：包含项（按目录汇总、单文件大小、总量）、排除项（原因）、目标卷剩余空间对比。

## 6. 备份目的地

### 配置模型

```uci
config target 'primary'
	option uuid '889f3973-5a54-4aa8-8d2e-3af58ba5a95e'
	option path '/sysupgrade-backup'
	option keep 5

config target 'fallback'
	option uuid ''
	option path '/sysupgrade-backup'
```

- USB 与 `/data` 是同一种东西："按 UUID 标识的持久卷 + 卷内路径"。
- 允许一个 primary 和一个可选 fallback。

### 写端（stage2 的 platform_pre_upgrade）

- x86 在 23.05 / 24.10 / 25.12 都没有定义 `platform_pre_upgrade`；stage2 在切换 ramfs 之前、旧系统仍完整且 `/data` 已挂载时调用它。插件在 `/lib/upgrade/zz-*.sh` 里按需定义（用 `type` 保护，其他 target 已定义则不覆盖）。
- 不覆盖 `platform_copy_config`：上游写 `/boot` 的逻辑保持原样，插件只额外写外置卷。
- 行为：读 UCI 配置，按 UUID 找卷（已挂载则复用挂载点，否则临时挂载），把 `/tmp/sysupgrade.tgz` 复制为带时间戳的副本，并写 `.stamp`（旧 rootfs UUID + tgz md5）。失败只记录日志，不阻塞升级。
- 好处：不需要 ramfs 工具集、不需要在 ramfs 里探测设备，也不改变任何 target 的升级逻辑。

### 读端（preinit）

- `/lib/preinit/79a_sysupgrade_restore` 在 stock `79_move_config` 之后执行：此时 `/boot` 副本已在 `/`。
- 挂目标卷（临时目录、只读/读写、用完立即 umount，避免与 fstab 叠挂）。
- 校验：当前 rootfs 的 ext4 UUID 必须与 `.stamp` 记录的旧 UUID 不同（证明升级确实发生过），且 tgz 的 md5 与记录一致；两者都满足才替换 `/sysupgrade.tgz`。若 `/boot`（或其他 stock 位置的）副本已存在，只清理外置副本（一次性语义）。
- 根文件系统识别：ext4 / f2fs 用超级块 UUID，squashfs 用只读超级块（前 96 字节）的 md5；无法识别时不自动恢复，stock 路径不受影响。
- 采用后删除卷上副本与 `.stamp`，避免普通重启时误恢复。
- 任何失败都保持 `/boot` 副本不动，不阻塞启动，并在控制台输出原因。

### 为什么始终双写 /boot

- 标准 squashfs+initramfs 镜像启动时，preinit 来自 initramfs，本插件的读端不会运行；只有 `/boot` 机制仍然有效。
- initramfs 模式下 `/boot` 是唯一可靠通道；双写成本几乎为零（当前备份 174KB）。

## 7. 保留与清理

- 命名：`sysupgrade-YYYYmmdd-HHMMSS-<revision>.tgz`。
- 清理在开机脚本里做（不在 ramfs 升级流程里）：保留最近 N 份或 N 天，支持"钉住"，并保证卷上最低剩余空间。
- LuCI 界面：时间、镜像版本、大小、钉住状态、删除；以后可加"用这份恢复"（写 `/sysupgrade.tgz` + 二次确认 + 提示重启）。

## 8. 失败语义

| 场景 | 行为 |
| --- | --- |
| 目标卷在 preinit 挂不上 | 使用 `/boot` 副本，控制台提示 |
| 卷上有陈旧副本（版本不匹配） | 不恢复；标记为 stale，不删除，避免误删有用的历史 |
| `/boot` 写失败（空间不足） | 升级继续，但必须显式报错；目标卷副本仍在 |
| 目标卷写失败 | 升级继续，`/boot` 副本仍在，显式报错 |
| 普通重启且卷上有旧副本 | 不恢复（一次性语义 + 戳记校验） |
| 读端脚本不存在（initramfs 模式） | 走 stock `/boot` 路径 |

## 9. 兼容性

| 维度 | 范围 |
| --- | --- |
| OpenWrt 版本 | 25.12（apk）起，源码兼容 23.05/24.10（opkg） |
| 目标/存储 | x86/64 ext4 root（/boot + nvme）；BPI-R4 FIT+eMMC（squashfs / f2fs overlay） |
| 启动方式 | 无 initramfs（x86 本机）：全功能；initramfs：读端降级为 stock 路径 |
| 目标卷文件系统 | ext4 为主；vfat/exfat 需按最弱语义实现（无权限位、rename 语义） |
| LuCI | JS view + `menu.d` + `acl.d`（23.05 与 25.12 通用，Lua 视图不用） |

## 10. 构建与打包

- 25.12 SDK（官方，x86_64）：
  `openwrt-sdk-25.12.7-x86-64_gcc-14.3.0_musl.Linux-x86_64.tar.zst`（约 271 MiB）
  `https://downloads.openwrt.org/releases/25.12.7/targets/x86/64/`
- 构建流程（`scripts/build-sdk.sh`）：解压 SDK → `./scripts/feeds update luci` → 把 `luci-app-sysupgrade-enhanced/` 复制到 `feeds/luci/applications/` → `feeds install luci-base` 与本包 → `.config` 里选中两者 → `make defconfig` → `make package/luci-app-sysupgrade-enhanced/compile V=s`。
- 产物：`bin/packages/<arch>/luci/<pkg>.apk`。只构建，不安装。
- 已用 25.12.7 SDK 构建成功（apk-tools 3.0.5）：`dist/luci-app-sysupgrade-enhanced-0.1.0-r1.apk`，`arch: noarch`，依赖 `libc luci-base`，脚本权限 0755、配置/JSON/JS 0644。`dist/` 已被忽略，不提交。
- 23.05：同一份包源码用 23.05 SDK（`openwrt-sdk-23.05.5-x86-64_gcc-12.3.0_musl.Linux-x86_64.tar.xz`）构建 `.ipk`（后续）。
- 插件是 `arch: all`（纯脚本 + LuCI），不依赖目标架构。
- 语言包：`po/<lang>/*.po` 由 `luci.mk` 生成 `luci-i18n-<app>-<LC alias>` 包（`zh_Hans` 的包名后缀是 `zh-cn`），构建时需要 `CONFIG_LUCI_LANG_zh_Hans=y`。当前产物：`dist/luci-i18n-sysupgrade-enhanced-zh-cn-0.apk`。

## 11. 验收用例（VM 上执行）

1. dry run 输出与真实 `sysupgrade -b` 解包清单完全一致。
2. 配置排除 GeoIP 后，备份体积显著下降，且被排除项出现在报告里。
3. 目标卷 = /data：升级时 `/boot` 与 `/data` 都有副本；重启后恢复成功，卷上副本被消费。
4. 模拟升级中断：普通重启不会恢复陈旧副本。
5. 拔掉/屏蔽目标卷：preinit 回退 `/boot`，升级结果不受影响。
6. `/boot` 空间不足：升级不被静默吞掉，日志可见，`/data` 副本可用于手工恢复。
7. 23.05（opkg）上构建并安装成功（后续）。
8. initramfs 启动镜像：读端跳过，`/boot` 路径正常。
9. 保留策略：超过 N 份后旧副本被清理，钉住的不被清理。

## 12. ASU 在线升级页（MVP，进行中）

- 菜单：`admin/system/sysupgrade-enhanced` 改为「增强型备份与升级」，`firstchild`，子页：备份与过滤（configuration.js，改 Tab 布局）、在线升级（upgrade.js）。
- 配置页 Tab：general（常规+预览）/ rules（过滤规则）/ targets（备份目标），`m.tabbed = true`。
- 升级页 MVP：
  - 读取 system board + rpc-sys packagelist 组装请求；
  - 表单：ASU URL（缺省 https://asu.misakacloud.dev）、目标版本、rootfs 大小（可选）、文件系统、附加包、保留配置；
  - **提交前参数预览**：模态展示完整 JSON 请求体，确认后才 POST `/api/v1/build`；
  - 202 → 按 request_hash 轮询（poll 5s），显示 imagebuilder_status 进度；完成展示镜像（名称/大小/sha256/链接）；
  - 安装：fs.exec 调 `/usr/libexec/sysupgrade-enhanced/fetch-image.sh`（下载 + sha256 校验到 /tmp/sysupgrade-image.bin，脚本不存在时降级为只给链接），确认后 `rpc-sys upgrade_start {keep}`，`ui.awaitReconnect`；
  - ACL 增加 rpc-sys packagelist/upgrade_start、system board/info、两个脚本的 file exec。
- 明确不做：boot 分区大小（等 asu-go 增加 kernel_size_mb 字段再说）、defaults 注入编辑器。

- 是否需要对备份做加密或额外校验和（gzip 自带 CRC32，`.stamp` 里有 md5）。
- USB 盘 exfat 的依赖是否默认安装。
- 过滤规则是否需要"按包归属"排除（例如整个包的所有文件）。
- 外置副本的历史保留是否要加"钉住/一键恢复"的 LuCI 操作。
