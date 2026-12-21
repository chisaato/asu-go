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

用官方 SDK 构建，不需要完整的 OpenWrt 构建树。

1. 下载并解压 SDK：<https://downloads.openwrt.org/> 下 `releases/<版本>/targets/<目标>/<子目标>/` 里的 `openwrt-sdk-*.Linux-x86_64.*` 压缩包（后缀随版本不同），例如 `releases/25.12.7/targets/x86/64/` 的 `openwrt-sdk-25.12.7-x86-64_gcc-14.3.0_musl.Linux-x86_64.tar.zst`，解压得到同名目录。本包是 `arch: all`，用哪个目标的 SDK 都可以，按路由器上的系统版本选 SDK 版本即可；SDK 版本决定包格式，25.12 及以后的 SDK 产出 `.apk`，23.05 / 24.10 的 SDK 产出 `.ipk`。
2. 把 SDK 根目录传给构建脚本，位置参数或环境变量 `OPENWRT_SDK` 都可以，脚本不内置默认路径：

   ```sh
   scripts/build-sdk.sh /path/to/openwrt-sdk-25.12.7-x86-64_gcc-14.3.0_musl.Linux-x86_64
   # 或
   OPENWRT_SDK=/path/to/openwrt-sdk-25.12.7-x86-64_gcc-14.3.0_musl.Linux-x86_64 scripts/build-sdk.sh
   ```

产物在 SDK 的 `bin/packages/<arch>/luci/` 下。安装与测试在虚拟机 OpenWrt 上进行，不要直接装到生产路由器。

## 设计要点

- 不修改 upstream 文件：通过 `sysupgrade_init_conffiles` hook、`/lib/preinit/*` 加载顺序和 `platform_pre_upgrade` 接入。
- `/boot` 永远保留一份备份兜底，外置卷是增强而不是替代。
- 外置副本带 `.stamp`（旧 rootfs UUID + md5），只在确认发生过升级且校验一致时恢复。
