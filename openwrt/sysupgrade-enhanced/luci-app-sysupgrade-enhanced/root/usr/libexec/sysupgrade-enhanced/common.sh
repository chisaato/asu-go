#!/bin/sh
# 增强型自定义升级：共享 shell 函数库。
# 运行环境是完整 rootfs（sysupgrade / preinit / init 脚本 / LuCI），不依赖 ramfs 专用工具。
# 约定：任何函数失败都不得阻塞升级或启动。

SUE_CONFIG=sysupgrade-enhanced
SUE_MOUNT_MP=
SUE_MOUNT_OURS=0

sue_log() {
	echo "sysupgrade-enhanced: $*" >&2
	if command -v logger >/dev/null 2>&1; then
		logger -t sysupgrade-enhanced "$*" 2>/dev/null
	fi
	return 0
}

# 文件大小（字节）。路由器上不一定有 stat，用 wc -c。
sue_file_size() {
	[ -e "$1" ] || {
		echo 0
		return 0
	}
	wc -c <"$1" 2>/dev/null | tr -d ' ' || echo 0
}

# 读取块设备的一段字节，输出为十六进制。
sue_read_hex() { # <dev> <skip> <count>
	dd if="$1" bs=1 skip="$2" count="$3" 2>/dev/null |
		hexdump -v -e "$3/1 \"%02x\""
}

# 块设备的稳定身份标识：<fs>:<hex>，无法识别时返回 1。
# ext4/f2fs 用超级块 UUID；squashfs 没有 UUID，用只读超级块（前 96 字节）的 md5。
# 偏移依据 Linux 源码：ext4 超级块 1024、s_uuid +104；f2fs 超级块 1024、uuid +108；
# squashfs 超级块从 0 开始、共 96 字节且只读。
sue_dev_ident() {
	local dev="$1"
	[ -b "$dev" ] || return 1
	case "$(sue_read_hex "$dev" 0 4)" in
		68737173) # "hsqs"
			printf 'squashfs:%s' "$(dd if="$dev" bs=1 count=96 2>/dev/null | md5sum | cut -d' ' -f1)"
			return 0
			;;
	esac
	case "$(sue_read_hex "$dev" 1024 4)" in
		1020f5f2) # f2fs
			printf 'f2fs:%s' "$(sue_read_hex "$dev" 1132 16)"
			return 0
			;;
	esac
	if [ "$(sue_read_hex "$dev" 1080 2)" = "53ef" ]; then
		printf 'ext4:%s' "$(sue_read_hex "$dev" 1128 16)"
		return 0
	fi
	return 1
}

# 在整个 /dev 里按 UUID 查找块设备（UUID 可带连字符）。
sue_find_dev_by_uuid() {
	local want="$1" dev
	want=$(printf '%s' "$want" | tr 'A-F' 'a-f' | tr -d '-')
	[ -n "$want" ] || return 1
	for dev in /dev/sd* /dev/vd* /dev/nvme*n* /dev/mmcblk*; do
		[ -b "$dev" ] || continue
		[ "$(sue_dev_uuid "$dev")" = "$want" ] && {
			echo "$dev"
			return 0
		}
	done
	return 1
}

# UUID 已经挂载时输出挂载点（可能为空）。
sue_existing_mount() {
	local dev
	dev=$(sue_find_dev_by_uuid "$1") || return 1
	awk -v d="$dev" '$1 == d { print $2; exit }' /proc/mounts
}

# 确保 UUID 对应的卷已挂载。
# 结果放在 SUE_MOUNT_MP；SUE_MOUNT_OURS=1 表示由本函数挂载，需要 sue_release_mount。
sue_ensure_mounted() {
	local uuid="$1" dev mp
	SUE_MOUNT_MP=
	SUE_MOUNT_OURS=0
	mp=$(sue_existing_mount "$uuid")
	if [ -n "$mp" ]; then
		SUE_MOUNT_MP="$mp"
		return 0
	fi
	dev=$(sue_find_dev_by_uuid "$uuid") || {
		sue_log "找不到 UUID $uuid 的卷"
		return 1
	}
	mp="/tmp/sue-mnt-$(printf '%s' "$uuid" | tr -d '-')"
	mkdir -p "$mp"
	if mount -t ext4 -o rw,noatime "$dev" "$mp" 2>/dev/null ||
		mount -o rw,noatime "$dev" "$mp" 2>/dev/null; then
		SUE_MOUNT_MP="$mp"
		SUE_MOUNT_OURS=1
		return 0
	fi
	sue_log "挂载 $dev（UUID $uuid）失败"
	rmdir "$mp" 2>/dev/null
	return 1
}

sue_release_mount() {
	[ "$SUE_MOUNT_OURS" = 1 ] && umount "$SUE_MOUNT_MP" 2>/dev/null
	SUE_MOUNT_MP=
	SUE_MOUNT_OURS=0
	return 0
}

# 指定挂载点（默认 /）背后的块设备。
sue_root_dev() {
	local mp="${1:-/}" majmin sys
	majmin=$(awk -v mp="$mp" '$5 == mp { print $3; exit }' /proc/self/mountinfo)
	[ -n "$majmin" ] || return 1
	sys=$(readlink -f "/sys/dev/block/$majmin" 2>/dev/null)
	[ -n "$sys" ] || return 1
	echo "/dev/${sys##*/}"
}

# 当前 rootfs 的身份标识（用于判断升级是否真的发生过）。
# 完整系统中优先 /rom（squashfs 根）；preinit 时 / 就是根文件系统。
sue_current_rootfs_ident() {
	local dev
	if [ -d /rom ] && [ -n "$(awk '$5 == "/rom" { print $3; exit }' /proc/self/mountinfo)" ]; then
		dev=$(sue_root_dev /rom)
	else
		dev=$(sue_root_dev /)
	fi
	[ -n "$dev" ] || return 1
	sue_dev_ident "$dev"
}

# 写端：在 stage2 之前（旧系统仍完整）把已生成的备份复制到外置卷。
sue_save_backup() {
	local src="${UPGRADE_BACKUP:-/tmp/sysupgrade.tgz}"
	local old_ident ts md5 role enabled uuid path f
	[ -f "$src" ] || return 0
	old_ident=$(sue_current_rootfs_ident 2>/dev/null)
	ts=$(date +%Y%m%d-%H%M%S)
	md5=$(md5sum "$src" | cut -d' ' -f1)
	for role in primary fallback; do
		enabled=$(uci -q get "$SUE_CONFIG.$role.enabled" 2>/dev/null)
		uuid=$(uci -q get "$SUE_CONFIG.$role.uuid" 2>/dev/null)
		path=$(uci -q get "$SUE_CONFIG.$role.path" 2>/dev/null)
		[ "$enabled" = 1 ] && [ -n "$uuid" ] || continue
		sue_ensure_mounted "$uuid" || continue
		path="${path:-/sysupgrade-backup}"
		mkdir -p "$SUE_MOUNT_MP$path"
		f="$SUE_MOUNT_MP$path/sysupgrade-$ts.tgz"
		if cp -f "$src" "$f"; then
			{
				printf 'old_rootfs_ident=%s\n' "$old_ident"
				printf 'tgz_md5=%s\n' "$md5"
				printf 'created=%s\n' "$ts"
			} >"$f.stamp"
			sync
			sue_log "已外置备份到 $f"
		else
			rm -f "$f"
			sue_log "写入外置卷 $uuid 失败"
		fi
		sue_release_mount
	done
	return 0
}

# 读端：preinit 中在 stock 79_move_config 之后调用。
# 只在“确实发生过升级”（当前 rootfs 与写端记录的旧 rootfs 不同）且校验和一致时恢复。
sue_restore_backup() {
	local cur role enabled uuid path f ok
	cur=$(sue_current_rootfs_ident 2>/dev/null)
	for role in primary fallback; do
		enabled=$(uci -q get "$SUE_CONFIG.$role.enabled" 2>/dev/null)
		uuid=$(uci -q get "$SUE_CONFIG.$role.uuid" 2>/dev/null)
		path=$(uci -q get "$SUE_CONFIG.$role.path" 2>/dev/null)
		[ "$enabled" = 1 ] && [ -n "$uuid" ] || continue
		sue_ensure_mounted "$uuid" || continue
		path="${path:-/sysupgrade-backup}"
		f=$(ls -1t "$SUE_MOUNT_MP$path"/sysupgrade-*.tgz 2>/dev/null | head -1)
		if [ -z "$f" ]; then
			sue_release_mount
			continue
		fi
		ok=0
		if [ -f "$f.stamp" ]; then
			(
				. "$f.stamp"
				old="$old_rootfs_ident"
				[ -n "$old" ] || { [ -n "$old_rootfs_uuid" ] && old="ext4:$old_rootfs_uuid"; }
				[ -n "$old" ] || exit 1
				[ -n "$cur" ] && [ "$cur" != "$old" ] || exit 1
				[ -n "$tgz_md5" ] || exit 1
				[ "$(md5sum "$f" | cut -d' ' -f1)" = "$tgz_md5" ] || exit 1
			) && ok=1
		fi
		if [ "$ok" = 1 ]; then
			if [ -f /sysupgrade.tgz ]; then
				# /boot 的副本已经就位，外置副本只是重复
				rm -f "$f" "$f.stamp"
			elif cp -f "$f" /sysupgrade.tgz; then
				rm -f "$f" "$f.stamp"
				sync
				sue_log "已从 $role 卷恢复配置备份"
			fi
		else
			sue_log "$role 卷上的备份与本系统不匹配，忽略"
		fi
		sue_release_mount
	done
	return 0
}

# 清理历史副本：保留最近 keep 份 / keep_days 天，跳过钉住（.pin）的文件，
# 并在剩余空间低于 minfree（MB）时继续删最旧的未钉住副本。
sue_prune_dir() {
	local dir="$1" keep="${2:-0}" days="${3:-0}" minfree="${4:-0}"
	local files f n=0 avail
	[ -d "$dir" ] || return 0
	files=$(ls -1t "$dir"/sysupgrade-*.tgz 2>/dev/null)
	for f in $files; do
		n=$((n + 1))
		[ -f "$f.pin" ] && continue
		if [ "$keep" -gt 0 ] && [ "$n" -le "$keep" ]; then
			continue
		fi
		if [ "$days" -gt 0 ] && [ -z "$(find "$f" -mtime +"$days" 2>/dev/null)" ]; then
			continue
		fi
		rm -f "$f" "$f.stamp"
	done
	if [ "$minfree" -gt 0 ]; then
		avail=$(df -Pm "$dir" | awk 'NR==2 { print $4 }')
		for f in $files; do
			[ "${avail:-0}" -ge "$minfree" ] && break
			[ -f "$f" ] || continue
			[ -f "$f.pin" ] && continue
			rm -f "$f" "$f.stamp"
			avail=$(df -Pm "$dir" | awk 'NR==2 { print $4 }')
		done
	fi
	return 0
}
