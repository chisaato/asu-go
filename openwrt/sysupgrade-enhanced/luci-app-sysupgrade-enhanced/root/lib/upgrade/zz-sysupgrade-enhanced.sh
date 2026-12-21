#!/bin/sh
# 增强型自定义升级：sysupgrade 接缝。
# 由 include /lib/upgrade（/lib/functions.sh 的 include）加载，加载顺序按文件名排序；
# zz- 前缀保证在 platform.sh 之后。

[ -f /usr/libexec/sysupgrade-enhanced/common.sh ] &&
	. /usr/libexec/sysupgrade-enhanced/common.sh

# ---------- 备份清单过滤 ----------

sue_filter_rules=/tmp/sysupgrade-enhanced-rules

sue_collect_path() {
	[ -n "$1" ] || return 0
	printf '%s\t%s\n' "$2" "$1" >>"$sue_filter_rules"
}

sue_collect_rule() {
	local sec="$1" enabled type size
	config_get_bool enabled "$sec" enabled 1
	[ "$enabled" = 1 ] || return 0
	config_get type "$sec" type exclude
	case "$type" in
		max_size)
			config_get size "$sec" size_mb 0
			printf 'max_size\t%s\n' "$size" >>"$sue_filter_rules"
			;;
		*)
			config_list_foreach "$sec" path sue_collect_path "$type"
			;;
	esac
}

# 返回 0 表示保留该路径。
sue_path_keep() {
	local mode="$1" path="$2" type arg bytes hit=0 matched_include=0 excluded=0
	if [ "$mode" = whitelist ]; then
		while IFS='	' read -r type arg; do
			[ "$type" = include ] && [ -n "$arg" ] || continue
			case "$path" in $arg) hit=1 ;; esac
		done <"$sue_filter_rules"
		[ "$hit" = 1 ] || return 1
	fi
	while IFS='	' read -r type arg; do
		[ -n "$arg" ] || continue
		case "$type" in
			exclude) case "$path" in $arg) excluded=1 ;; esac ;;
			include) case "$path" in $arg) matched_include=1 ;; esac ;;
			max_size)
				bytes=$(sue_file_size "$path")
				[ "$arg" -gt 0 ] && [ "$bytes" -gt $((arg * 1024 * 1024)) ] && excluded=1
				;;
		esac
	done <"$sue_filter_rules"
	[ "$excluded" = 1 ] && [ "$matched_include" = 0 ] && return 1
	return 0
}

# sysupgrade_init_conffiles hook：参数是 /tmp/sysupgrade.conffiles。
sue_filter_list() {
	local list="$1" mode warn tmp path size total=0
	[ -f /etc/config/sysupgrade-enhanced ] || return 0
	[ -f "$list" ] || return 0
	[ -f /lib/functions.sh ] && . /lib/functions.sh
	command -v config_load >/dev/null 2>&1 || return 0
	config_load sysupgrade-enhanced
	config_get mode settings mode default
	config_get warn settings size_warn_mb 0
	rm -f "$sue_filter_rules"
	config_foreach sue_collect_rule rule
	[ -f "$sue_filter_rules" ] || return 0
	tmp="$list.sue"
	: >"$tmp"
	while IFS= read -r path; do
		[ -n "$path" ] || continue
		if sue_path_keep "$mode" "$path"; then
			echo "$path" >>"$tmp"
			size=$(sue_file_size "$path")
			total=$((total + size))
		else
			size=$(sue_file_size "$path")
			[ -n "${SUE_REPORT:-}" ] && printf '%s\t%s\n' "$path" "$size" >>"$SUE_REPORT"
		fi
	done <"$list"
	cat "$tmp" >"$list"
	rm -f "$tmp"
	if [ "$warn" -gt 0 ] && [ "$total" -gt $((warn * 1024 * 1024)) ]; then
		. /usr/libexec/sysupgrade-enhanced/common.sh 2>/dev/null
		command -v sue_log >/dev/null 2>&1 &&
			sue_log "备份清单约 $((total / 1024))KB，超过告警阈值 ${warn}MB"
	fi
	return 0
}

if command -v uci >/dev/null 2>&1 && [ -f /etc/config/sysupgrade-enhanced ]; then
	sysupgrade_init_conffiles="$sysupgrade_init_conffiles sue_filter_list"
fi

# ---------- 写端：备份外置 ----------
# stage2 在切换到 ramfs 之前、旧系统仍完整且 /data 已挂载时调用 platform_pre_upgrade。
# x86（23.05-25.12）没有定义它；其他 target 若已有定义则不覆盖。

if ! type platform_pre_upgrade >/dev/null 2>&1; then
	platform_pre_upgrade() {
		[ -x /usr/libexec/sysupgrade-enhanced/common.sh ] || return 0
		(
			. /usr/libexec/sysupgrade-enhanced/common.sh
			sue_save_backup
		)
		return 0
	}
fi
