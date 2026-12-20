package mirrorcache

import (
	"path"
	"strings"
	"time"
)

// fileSuffixes 是视为大文件（包、镜像）的后缀；其余一律按索引处理，默认更安全。
var fileSuffixes = []string{
	".apk", ".ipk", ".tar", ".tar.gz", ".tar.xz", ".tar.zst",
	".img", ".img.gz", ".zst", ".xz", ".bin", ".squashfs", ".manifest",
}

// ttlFor 按上游路径的 basename 选择本次请求使用的 TTL。
func (c *Cache) ttlFor(rest string, lim limits) time.Duration {
	return classifyTTL(rest, lim.indexTTL, lim.fileTTL)
}

// classifyTTL 是大文件/索引分类规则：包与镜像用 fileTTL，索引、签名等其余文件用 indexTTL。
func classifyTTL(rest string, indexTTL, fileTTL time.Duration) time.Duration {
	base := strings.ToLower(path.Base(rest))
	for _, suffix := range fileSuffixes {
		if strings.HasSuffix(base, suffix) {
			return fileTTL
		}
	}
	return indexTTL
}
