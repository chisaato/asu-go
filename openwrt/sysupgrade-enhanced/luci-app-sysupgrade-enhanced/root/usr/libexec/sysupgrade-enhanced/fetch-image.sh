#!/bin/sh
# 下载 ASU 构建出的固件镜像到 /tmp 并校验 sha256。
# 用法：fetch-image.sh <url> <sha256>
# 成功：镜像写入 /tmp/sysupgrade-image.bin，exit 0；失败：exit 非 0。
set -eu

URL="${1:-}"
WANT="${2:-}"
OUT=/tmp/sysupgrade-image.bin

[ -n "$URL" ] && [ -n "$WANT" ] || {
	echo "用法: fetch-image.sh <url> <sha256>" >&2
	exit 2
}

TMP="$OUT.part"
# wget 在 OpenWrt 上是 busybox applet 或 uclient-fetch 的包装，-q 减少输出。
rm -f "$TMP" "$OUT"
if ! wget -O "$TMP" "$URL"; then
	echo "下载失败: $URL" >&2
	rm -f "$TMP"
	exit 1
fi

GOT=$(sha256sum "$TMP" | cut -d' ' -f1)
[ "$GOT" = "$WANT" ] || {
	echo "sha256 不匹配: 期望 $WANT 实际 $GOT" >&2
	rm -f "$TMP"
	exit 1
}

mv -f "$TMP" "$OUT"
sync
echo "已下载并校验: $OUT ($(wc -c <"$OUT") 字节)"
exit 0
