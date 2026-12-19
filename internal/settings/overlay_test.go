package settings

import (
	"reflect"
	"testing"

	"github.com/chisaato/asu-go/internal/config"
)

func TestDecodeOverlay(t *testing.T) {
	for _, empty := range [][]byte{nil, {}, []byte("  \n\t")} {
		values, err := DecodeOverlay(empty)
		if err != nil || len(values) != 0 {
			t.Fatalf("空文本应返回空 map: %v %v", values, err)
		}
	}

	values, err := DecodeOverlay([]byte("queue:\n  max_concurrent_builds: 4\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := LookupPath(values, "queue.max_concurrent_builds"); got != 4 {
		t.Fatalf("期望 4，得到 %#v", got)
	}

	if _, err := DecodeOverlay([]byte("- a\n- b\n")); err == nil {
		t.Fatal("非对象文本应被拒绝")
	}
}

func TestEncodeOverlay(t *testing.T) {
	empty, err := EncodeOverlay(map[string]any{})
	if err != nil || len(empty) != 0 {
		t.Fatalf("空 map 应编码为空文本: %q %v", empty, err)
	}

	input := map[string]any{
		"queue": map[string]any{"max_concurrent_builds": 4},
		"runner": map[string]any{
			"mirrors": []any{map[string]any{"from": "https://a/", "to": "https://b/"}},
		},
	}
	data, err := EncodeOverlay(input)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeOverlay(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decoded, input) {
		t.Fatalf("往返不一致:\nwant %#v\ngot  %#v", input, decoded)
	}
}

func TestEffectiveValues(t *testing.T) {
	schema := DefaultSchema()
	values, err := EffectiveValues(config.Default(), schema)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, section := range schema.Sections {
		count += len(section.Fields)
	}
	if len(values) != count {
		t.Fatalf("每个 schema 字段都应有生效值: %d != %d", len(values), count)
	}
	if got := values["queue.max_concurrent_builds"]; got != 2 {
		t.Errorf("queue.max_concurrent_builds = %#v, 期望 2", got)
	}
	if got := values["admin.session_ttl"]; got != "24h0m0s" {
		t.Errorf("admin.session_ttl = %#v, 期望 24h0m0s", got)
	}
	if got := values["admin.oidc.client_secret"]; got != "" {
		t.Errorf("secret 应置空: %#v", got)
	}
	if got, ok := values["runner.mirrors"].([]any); !ok || len(got) != 0 {
		t.Errorf("runner.mirrors = %#v, 期望空列表", values["runner.mirrors"])
	}
}
