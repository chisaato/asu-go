package settings

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/chisaato/asu-go/internal/config"
	"gopkg.in/yaml.v3"
)

func TestRegistryCoversDynamicConfig(t *testing.T) {
	got := map[string]bool{}
	for _, def := range Registry() {
		if got[def.Key] {
			t.Errorf("注册表键重复: %s", def.Key)
		}
		got[def.Key] = true
	}
	want := overlayLeafPaths(t)
	for path := range want {
		if !got[path] {
			t.Errorf("注册表缺少动态字段: %s", path)
		}
	}
	for path := range got {
		if !want[path] {
			t.Errorf("注册表多出非动态字段: %s", path)
		}
	}
}

func TestRegistryDefaultsMatchConfig(t *testing.T) {
	tree := map[string]any{}
	for _, def := range Registry() {
		setNested(tree, def.Key, def.Default)
	}
	raw, err := yaml.Marshal(tree)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := config.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("注册表默认值必须能被严格解码: %v\n%s", err, raw)
	}
	got, err := yaml.Marshal(decoded)
	if err != nil {
		t.Fatal(err)
	}
	want, err := yaml.Marshal(config.Default())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("注册表默认值与 config.Default() 不一致:\n--- got\n%s\n--- want\n%s", got, want)
	}
}

func TestRegistryDefinitions(t *testing.T) {
	validKinds := map[Kind]bool{KindString: true, KindInt: true, KindBool: true, KindDuration: true, KindFloat: true, KindStringList: true, KindMirrorList: true}
	validStages := map[Stage]bool{StageImmediate: true, StageNextBuild: true, StageRestart: true}
	secrets := 0
	for _, def := range Registry() {
		if !validKinds[def.Kind] {
			t.Errorf("%s: 非法类型 %q", def.Key, def.Kind)
		}
		if !validStages[def.Stage] {
			t.Errorf("%s: 非法阶段 %q", def.Key, def.Stage)
		}
		if def.Section == "" || def.Label == "" || def.Description == "" {
			t.Errorf("%s: 缺少分区、标签或说明", def.Key)
		}
		if def.Secret {
			secrets++
		}
		value, err := Coerce(def.Kind, def.Default)
		if err != nil {
			t.Errorf("%s: 默认值无法按 %s 解析: %v", def.Key, def.Kind, err)
			continue
		}
		if err := ValidateValue(def, value); err != nil {
			t.Errorf("%s: 默认值未通过校验: %v", def.Key, err)
		}
	}
	if secrets != 1 {
		t.Errorf("应只有 admin.oidc.client_secret 是 secret，实际 %d 个", secrets)
	}
	if def := RegistryByKey()["admin.oidc.client_secret"]; !def.Secret {
		t.Error("admin.oidc.client_secret 必须标记为 secret")
	}
}

func TestCoerce(t *testing.T) {
	for _, tc := range []struct {
		kind Kind
		in   any
		want any
	}{
		{KindInt, float64(4), 4},
		{KindInt, int64(4), 4},
		{KindFloat, 2, float64(2)},
		{KindDuration, "15m", mustDuration(t, "15m")},
		{KindStringList, []any{"a", "b"}, []string{"a", "b"}},
		{KindMirrorList, []any{map[string]any{"from": "https://a/", "to": "https://b/"}}, []config.Mirror{{From: "https://a/", To: "https://b/"}}},
	} {
		got, err := Coerce(tc.kind, tc.in)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Coerce(%s, %#v) = %#v, %v; 期望 %#v", tc.kind, tc.in, got, err, tc.want)
		}
	}
	for _, tc := range []struct {
		kind Kind
		in   any
	}{
		{KindInt, 1.5},
		{KindInt, "4"},
		{KindDuration, "abc"},
		{KindBool, "true"},
		{KindStringList, []any{1}},
		{KindMirrorList, []any{map[string]any{"from": "https://a/"}}},
	} {
		if _, err := Coerce(tc.kind, tc.in); err == nil {
			t.Errorf("Coerce(%s, %#v) 应失败", tc.kind, tc.in)
		}
	}
}

func mustDuration(t *testing.T, text string) time.Duration {
	t.Helper()
	d, err := time.ParseDuration(text)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func setNested(tree map[string]any, path string, value any) {
	parts := strings.Split(path, ".")
	current := tree
	for _, part := range parts[:len(parts)-1] {
		next, ok := current[part].(map[string]any)
		if !ok {
			next = map[string]any{}
			current[part] = next
		}
		current = next
	}
	current[parts[len(parts)-1]] = value
}
