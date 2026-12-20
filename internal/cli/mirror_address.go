package cli

import (
	"net"
	"os"
	"strings"

	"go.uber.org/zap"
)

// resolveMirrorCacheURL 计算构建容器访问内嵌镜像缓存应使用的基地址。
// 优先使用手工覆盖；否则按监听地址与本机网络推断。推断不可靠时返回 false，
// 由调用方提示用户设置 mirror_cache.url。
func resolveMirrorCacheURL(override, listen string, logger *zap.Logger) (string, bool) {
	log := logger.With(zap.String("component", "mirror-cache"))
	if override = strings.TrimSpace(override); override != "" {
		return strings.TrimRight(override, "/"), true
	}
	if strings.HasPrefix(listen, "unix:") {
		log.Warn("unix socket 监听无法被构建容器以 HTTP 访问，请设置 mirror_cache.url", zap.String("listen", listen))
		return "", false
	}
	host, port, err := net.SplitHostPort(listen)
	if err != nil || port == "" {
		log.Warn("无法从监听地址推断镜像缓存地址，请设置 mirror_cache.url", zap.String("listen", listen))
		return "", false
	}
	if host != "" && host != "0.0.0.0" && host != "::" && !isLoopbackHost(host) {
		return "http://" + net.JoinHostPort(host, port), true
	}
	if isLoopbackHost(host) {
		log.Warn("服务只监听回环地址，构建容器无法访问镜像缓存；请改监听地址或设置 mirror_cache.url", zap.String("listen", listen))
		return "", false
	}
	ip := reachableIP()
	if ip == "" {
		log.Warn("无法确定构建容器可访问的本机地址，请设置 mirror_cache.url")
		return "", false
	}
	return "http://" + net.JoinHostPort(ip, port), true
}

func isLoopbackHost(host string) bool {
	if host == "" {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// reachableIP 返回最可能被同主机容器访问到的地址：容器内取本容器 IPv4，
// 否则取默认路由的源地址（局域网地址），最后退回第一个非回环 IPv4。
func reachableIP() string {
	if inContainer() {
		if ip := firstNonLoopbackIPv4(); ip != "" {
			return ip
		}
	}
	if conn, err := net.Dial("udp", "8.8.8.8:80"); err == nil {
		ip := conn.LocalAddr().(*net.UDPAddr).IP.String()
		_ = conn.Close()
		return ip
	}
	return firstNonLoopbackIPv4()
}

func firstNonLoopbackIPv4() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, addr := range addrs {
		network, ok := addr.(*net.IPNet)
		if !ok || network.IP.IsLoopback() {
			continue
		}
		if ip := network.IP.To4(); ip != nil {
			return ip.String()
		}
	}
	return ""
}

func inContainer() bool {
	for _, marker := range []string{"/.dockerenv", "/run/.containerenv"} {
		if _, err := os.Stat(marker); err == nil {
			return true
		}
	}
	return false
}
