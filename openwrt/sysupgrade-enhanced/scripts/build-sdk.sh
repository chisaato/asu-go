#!/bin/sh
# 用官方 SDK 构建 luci-app-sysupgrade-enhanced（只构建，不安装）。
# 用法：scripts/build-sdk.sh [SDK 根目录]
set -eu

REPO=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
PKG=luci-app-sysupgrade-enhanced
SDK=${1:-/mnt/cache-mix/opencode-work/openwrt-sdk/openwrt-sdk-25.12.7-x86-64_gcc-14.3.0_musl.Linux-x86_64}

[ -d "$SDK" ] || {
	echo "SDK 不存在: $SDK" >&2
	exit 1
}

cd "$SDK"

[ -d feeds/luci ] || ./scripts/feeds update luci
mkdir -p feeds/luci/applications
rm -rf "feeds/luci/applications/$PKG"
cp -a "$REPO/luci-app-sysupgrade-enhanced" "feeds/luci/applications/$PKG"
./scripts/feeds install luci-base
# feeds install 依赖 update 时生成的索引；新复制的包直接建符号链接。
mkdir -p package/feeds/luci
ln -sfn "../../../feeds/luci/applications/$PKG" "package/feeds/luci/$PKG"

grep -q "^CONFIG_PACKAGE_luci-base=[my]" .config 2>/dev/null ||
	echo "CONFIG_PACKAGE_luci-base=m" >>.config
grep -q "^CONFIG_PACKAGE_$PKG=m" .config 2>/dev/null ||
	echo "CONFIG_PACKAGE_$PKG=m" >>.config
# po/ 里的语言包只有在对应语言开启时才会生成。
grep -q "^CONFIG_LUCI_LANG_zh_Hans=y" .config 2>/dev/null ||
	echo "CONFIG_LUCI_LANG_zh_Hans=y" >>.config
grep -q "^CONFIG_PACKAGE_luci-i18n-$PKG-zh-cn=[my]" .config 2>/dev/null ||
	echo "CONFIG_PACKAGE_luci-i18n-$PKG-zh-cn=y" >>.config

make defconfig
make "package/feeds/luci/$PKG/compile" V=s

find bin/packages -name '*sysupgrade-enhanced*.apk' -o -name '*sysupgrade-enhanced*.ipk' | sort
