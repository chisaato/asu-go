package settings

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/chisaato/asu-go/internal/config"
	"gopkg.in/yaml.v3"
)

// DecodeOverlay 把配置覆盖文本解析为嵌套 map，空文本返回空 map。
func DecodeOverlay(data []byte) (map[string]any, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return map[string]any{}, nil
	}
	var values map[string]any
	if err := yaml.Unmarshal(data, &values); err != nil {
		return nil, fmt.Errorf("解析配置覆盖: %w", err)
	}
	if values == nil {
		values = map[string]any{}
	}
	return values, nil
}

// EncodeOverlay 把嵌套 map 编码为 YAML 文本，空 map 返回空文本。
func EncodeOverlay(values map[string]any) ([]byte, error) {
	if len(values) == 0 {
		return []byte{}, nil
	}
	data, err := yaml.Marshal(values)
	if err != nil {
		return nil, fmt.Errorf("编码配置覆盖: %w", err)
	}
	return data, nil
}

// LookupPath 按点路径在嵌套 map 中取值，例如 queue.job_timeout。
func LookupPath(values map[string]any, path string) (any, bool) {
	var current any = values
	for _, part := range strings.Split(path, ".") {
		next, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		if current, ok = next[part]; !ok {
			return nil, false
		}
	}
	return current, true
}

// EffectiveValues 把当前生效配置按 schema 的字段路径展开。
// 通过 YAML 编解码而不是反射字段，保证结果与 config 结构和 yaml 标签一致。
func EffectiveValues(cfg config.Config, schema Schema) (map[string]any, error) {
	raw, err := yaml.Marshal(cfg)
	if err != nil {
		return nil, fmt.Errorf("序列化生效配置: %w", err)
	}
	var tree map[string]any
	if err := yaml.Unmarshal(raw, &tree); err != nil {
		return nil, fmt.Errorf("解析生效配置: %w", err)
	}
	values := make(map[string]any)
	for _, section := range schema.Sections {
		for _, field := range section.Fields {
			value, ok := LookupPath(tree, field.Path)
			if !ok {
				continue
			}
			if field.Secret {
				value = ""
			}
			values[field.Path] = value
		}
	}
	return values, nil
}
