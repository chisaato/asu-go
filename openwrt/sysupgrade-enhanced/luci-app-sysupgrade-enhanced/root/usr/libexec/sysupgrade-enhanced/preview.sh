#!/bin/sh
# dry run：展示本次备份的最终清单、被排除项与目标卷剩余空间。需要 root。
set -u

LIB=/usr/libexec/sysupgrade-enhanced/common.sh
[ -x "$LIB" ] || {
	echo "缺少 $LIB"
	exit 1
}
. "$LIB"

tmp=$(mktemp -d /tmp/sue-preview.XXXXXX) || exit 1
trap 'rm -rf "$tmp"' EXIT

SUE_REPORT="$tmp/report"
export SUE_REPORT

/sbin/sysupgrade -l >"$tmp/list" 2>"$tmp/err"
rc=$?

echo "== 备份清单 =="
total=0
while IFS= read -r p; do
	[ -n "$p" ] || continue
	case "$p" in
		/*) f="$p" ;;
		*) f="/$p" ;;
	esac
	s=$(sue_file_size "$f")
	total=$((total + s))
	printf '%12s  %s\n' "$s" "$f"
done <"$tmp/list"
printf '合计: %s 字节（%s 项）\n' "$total" "$(wc -l <"$tmp/list")"

if [ -s "$tmp/report" ]; then
	echo
	echo "== 被排除（路径	原大小）=="
	cat "$tmp/report"
fi

if [ -s "$tmp/err" ]; then
	echo
	echo "== sysupgrade 输出 =="
	cat "$tmp/err"
fi

echo
echo "== 目标卷 =="
for role in primary fallback; do
	enabled=$(uci -q get "$SUE_CONFIG.$role.enabled")
	uuid=$(uci -q get "$SUE_CONFIG.$role.uuid")
	[ "$enabled" = 1 ] && [ -n "$uuid" ] || continue
	if sue_ensure_mounted "$uuid"; then
		printf '%s (%s): ' "$role" "$uuid"
		df -Ph "$SUE_MOUNT_MP" | awk 'NR==2 { print $4 " 可用 / " $2 " 总计" }'
		sue_release_mount
	else
		echo "$role ($uuid): 不可用"
	fi
done

exit $rc
