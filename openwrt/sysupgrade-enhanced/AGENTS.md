# AGENTS.md

OpenWrt 侧的升级增强插件（中文名：增强型自定义升级），LuCI 应用 + 纯用户态 shell/ucode 接缝脚本。设计见 `docs/spec.md`。

## 支持范围

- 首发目标：OpenWrt 25.12（apk 包管理）。
- 向后兼容到 23.05（opkg），不再支持更早版本。24.10 也在兼容范围内。
- 插件为 `arch: all`，不依赖目标架构，不涉及内核。

## 工作原则

- 只用官方 SDK 构建，不维护完整 OpenWrt 构建树。
- 不改 upstream 文件：通过 `/lib/upgrade/*.sh` 的 include 顺序、`sysupgrade_init_conffiles` hook、`/lib/preinit/*` 的 glob 顺序接入。
- `/boot` 始终保留一份备份兜底，即使主目的地是外置卷。
- 任何失败都必须显式可见，不允许静默吞掉配置备份。
- 产出先构建 APK，不安装；在虚拟机 OpenWrt 上测试，不直接动生产路由器。
- 仓库内不提交 SDK、构建产物与 `.apk`/`.ipk`（放 `dist/` 并 ignore，或由构建命令生成）。
