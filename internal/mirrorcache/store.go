package mirrorcache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.uber.org/zap"
)

// entryMeta 是缓存条目的元数据，与数据文件同名存放为 .json。
type entryMeta struct {
	URL          string    `json:"url"`
	FetchedAt    time.Time `json:"fetched_at"`
	ETag         string    `json:"etag,omitempty"`
	LastModified string    `json:"last_modified,omitempty"`
	ContentType  string    `json:"content_type,omitempty"`
}

// keyFor 以完整上游 URL 的 sha256 作为缓存键。
func keyFor(upstream string) string {
	sum := sha256.Sum256([]byte(upstream))
	return hex.EncodeToString(sum[:])
}

// dirOf 是缓存键对应的两级目录中的一级分片。
func (c *Cache) dirOf(key string) string {
	return filepath.Join(c.dir, key[:2])
}

// dataPath 是缓存数据文件路径。
func (c *Cache) dataPath(key string) string {
	return filepath.Join(c.dirOf(key), key+".data")
}

// metaPath 是缓存元数据文件路径。
func (c *Cache) metaPath(key string) string {
	return filepath.Join(c.dirOf(key), key+".json")
}

// loadMeta 读取元数据；元数据或数据文件任一缺失都视为未命中。
func (c *Cache) loadMeta(key string) *entryMeta {
	b, err := os.ReadFile(c.metaPath(key))
	if err != nil {
		return nil
	}
	var meta entryMeta
	if err := json.Unmarshal(b, &meta); err != nil || meta.URL == "" {
		return nil
	}
	if _, err := os.Stat(c.dataPath(key)); err != nil {
		return nil
	}
	return &meta
}

// saveMeta 原子写入元数据。
func (c *Cache) saveMeta(key string, meta *entryMeta) error {
	dir := c.dirOf(key)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-meta-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, c.metaPath(key)); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}

// install 把已下载完成的临时文件放到位并写入元数据。
func (c *Cache) install(key, tmpPath string, meta *entryMeta) error {
	if err := os.MkdirAll(c.dirOf(key), 0o755); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, c.dataPath(key)); err != nil {
		return err
	}
	return c.saveMeta(key, meta)
}

// dropEntry 删除一个缓存条目。
func (c *Cache) dropEntry(key string) {
	_ = os.Remove(c.metaPath(key))
	_ = os.Remove(c.dataPath(key))
}

// cleanupTemp 清掉上次进程残留的临时文件。
func (c *Cache) cleanupTemp() {
	err := filepath.WalkDir(c.dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() || !strings.HasPrefix(d.Name(), ".tmp-") {
			return nil
		}
		if err := os.Remove(p); err != nil {
			c.logger.Warn("mirrorcache: 清理临时文件失败", zap.String("path", p), zap.Error(err))
		}
		return nil
	})
	if err != nil {
		c.logger.Warn("mirrorcache: 扫描缓存目录失败", zap.Error(err))
	}
}

// lruFile 是 LRU 清理时需要的数据文件信息。
type lruFile struct {
	path string
	mod  time.Time
	size int64
}

// enforceLRU 在总大小超过 maxBytes 时按 mtime 从旧到新删除，直到降到 90% 以下。
func (c *Cache) enforceLRU(maxBytes int64) {
	c.lruMu.Lock()
	defer c.lruMu.Unlock()

	var files []lruFile
	var total int64
	err := filepath.WalkDir(c.dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() || !strings.HasSuffix(p, ".data") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		files = append(files, lruFile{path: p, mod: info.ModTime(), size: info.Size()})
		total += info.Size()
		return nil
	})

	if err != nil {
		c.logger.Warn("mirrorcache: 扫描缓存目录失败", zap.Error(err))
		return
	}
	if total <= maxBytes {
		return
	}

	limit := maxBytes * 9 / 10
	slices.SortFunc(files, func(a, b lruFile) int { return a.mod.Compare(b.mod) })
	for _, f := range files {
		if total <= limit {
			break
		}
		// 先删元数据再删数据，避免留下指向已删除数据的条目；
		// 已打开的文件在 POSIX 上仍可继续读取。
		if err := os.Remove(strings.TrimSuffix(f.path, ".data") + ".json"); err != nil && !os.IsNotExist(err) {
			continue
		}
		if err := os.Remove(f.path); err != nil {
			continue
		}
		total -= f.size
	}
}
