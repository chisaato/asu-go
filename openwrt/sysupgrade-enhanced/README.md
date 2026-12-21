# sysupgrade-enhanced（增强型自定义升级）

OpenWrt 侧的升级备份增强插件：过滤备份内容、把备份写到外置持久卷、管理历史副本。

- 首发目标 OpenWrt 25.12（apk），源码兼容 23.05 及之后的 opkg 系统；不再支持更早版本。
- LuCI 应用 + 纯用户态 shell 脚本，不涉及内核，`arch: all`。
- 设计文档：[`docs/spec.md`](docs/spec.md)。

## 目录

```
luci-app-sysupgrade-enhanced/   OpenWrt 包（Makefile、LuCI 视图、接缝脚本）
scripts/build-sdk.sh            用官方 SDK 构建（只构建，不安装）
```

## 构建

```sh
scripts/build-sdk.sh [SDK 根目录]
```

默认使用 `/mnt/cache-mix/opencode-work/openwrt-sdk/openwrt-sdk-25.12.7-x86-64_gcc-14.3.0_musl.Linux-x86_64`，
产物在 SDK 的 `bin/packages/<arch>/luci/` 下（`.apk`）。安装与测试在虚拟机 OpenWrt 上进行，不要直接装到生产路由器。

## 设计要点

- 不修改 upstream 文件：通过 `sysupgrade_init_conffiles` hook、`/lib/preinit/*` 加载顺序和 `platform_pre_upgrade` 接入。
- `/boot` 永远保留一份备份兜底，外置卷是增强而不是替代。
- 外置副本带 `.stamp`（旧 rootfs UUID + md5），只在确认发生过升级且校验一致时恢复。
