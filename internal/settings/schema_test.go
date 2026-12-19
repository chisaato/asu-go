package settings

import (
	"reflect"
	"testing"
	"time"

	"github.com/chisaato/asu-go/internal/config"
)

// overlayLeafPaths 把配置覆盖白名单按 Config 结构展开为叶子路径。
func overlayLeafPaths(t *testing.T) map[string]bool {
	t.Helper()
	root := reflect.TypeOf(config.Default())
	allowed := config.OverlayAllowed()
	paths := map[string]bool{}
	for section, fields := range allowed {
		sectionType, ok := yamlFieldType(root, section)
		if !ok {
			t.Fatalf("白名单 section %s 不在 Config 结构中", section)
		}
		for name := range fields {
			fieldType, ok := yamlFieldType(sectionType, name)
			if !ok {
				t.Fatalf("白名单字段 %s.%s 不在结构体中", section, name)
			}
			collectLeafPaths(section+"."+name, fieldType, paths)
		}
	}
	return paths
}

func collectLeafPaths(path string, t reflect.Type, out map[string]bool) {
	if t.Kind() == reflect.Struct && t != reflect.TypeOf(time.Duration(0)) {
		for i := 0; i < t.NumField(); i++ {
			name := yamlName(t.Field(i))
			if name == "" || name == "-" {
				continue
			}
			collectLeafPaths(path+"."+name, t.Field(i).Type, out)
		}
		return
	}
	out[path] = true
}

func TestDefaultSchemaCoversOverlayAllowed(t *testing.T) {
	schema := DefaultSchema()
	got := map[string]Field{}
	for _, section := range schema.Sections {
		for _, field := range section.Fields {
			if _, dup := got[field.Path]; dup {
				t.Errorf("schema 路径重复: %s", field.Path)
			}
			got[field.Path] = field
		}
	}
	want := overlayLeafPaths(t)
	for path := range want {
		if _, ok := got[path]; !ok {
			t.Errorf("schema 缺少白名单字段: %s", path)
		}
	}
	for path := range got {
		if !want[path] {
			t.Errorf("schema 多出非白名单字段: %s", path)
		}
	}
}

func TestDefaultSchemaMetadata(t *testing.T) {
	schema := DefaultSchema()
	validTypes := map[string]bool{
		"string": true, "text": true, "int": true, "float": true, "bool": true,
		"duration": true, "select": true, "string_list": true, "mirror_list": true,
		"path": true, "secret": true,
	}
	fields := map[string]Field{}
	for _, section := range schema.Sections {
		if section.ID == "" || section.Label == "" || section.Icon == "" {
			t.Errorf("section 缺少展示信息: %+v", section)
		}
		for _, field := range section.Fields {
			fields[field.Path] = field
			if field.Label == "" || field.Description == "" {
				t.Errorf("字段 %s 缺少标签或说明", field.Path)
			}
			if !validTypes[field.Type] {
				t.Errorf("字段 %s 类型非法: %s", field.Path, field.Type)
			}
			if field.Type == "select" && len(field.Options) == 0 {
				t.Errorf("字段 %s 是 select 但没有选项", field.Path)
			}
		}
	}
	for _, path := range []string{"queue.job_timeout", "build.default_rootfs_size_mb", "build.default_kernel_size_mb"} {
		if field, ok := fields[path]; !ok || field.ManagedBy != "build-defaults" {
			t.Errorf("%s 应由 build-defaults 管理: %+v", path, field)
		}
	}
	secret, ok := fields["admin.oidc.client_secret"]
	if !ok || !secret.Secret || secret.Type != "secret" {
		t.Errorf("admin.oidc.client_secret 应为 secret: %+v", secret)
	}
	if policy := fields["runtime.pull_policy"]; policy.Type != "select" || len(policy.Options) != 3 {
		t.Errorf("runtime.pull_policy 应为三选一的 select: %+v", policy)
	}
	for path := range fieldMetaByPath {
		if _, ok := fields[path]; !ok {
			t.Errorf("fieldMetaByPath 引用了不存在的字段: %s", path)
		}
	}
}
