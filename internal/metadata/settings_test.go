package metadata

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.uber.org/zap"
)

type fakeMetadataSettings struct {
	value SettingsValues
	err   error
	calls int
}

func (f *fakeMetadataSettings) MetadataSettings(context.Context) (SettingsValues, error) {
	f.calls++
	return f.value, f.err
}

func TestLoadSettingsDynamic(t *testing.T) {
	provider := &fakeMetadataSettings{value: SettingsValues{RefreshInterval: time.Minute, CacheTTL: time.Second}}
	fallback := SettingsValues{RefreshInterval: time.Hour, CacheTTL: time.Hour}
	got := loadSettings(context.Background(), provider, fallback, zap.NewNop())
	if got.RefreshInterval != time.Minute || got.CacheTTL != time.Second {
		t.Fatalf("应使用 provider 值: %+v", got)
	}
	// CacheTTL=0 是合法值（每次重新验证），不能被当作“未提供”。
	provider.value = SettingsValues{RefreshInterval: 2 * time.Minute, CacheTTL: 0}
	got = loadSettings(context.Background(), provider, fallback, zap.NewNop())
	if got.RefreshInterval != 2*time.Minute || got.CacheTTL != 0 {
		t.Fatalf("应读取最新值: %+v", got)
	}
	provider.err = errors.New("boom")
	got = loadSettings(context.Background(), provider, fallback, zap.NewNop())
	if got.RefreshInterval != time.Hour || got.CacheTTL != time.Hour {
		t.Fatalf("读取失败应回退: %+v", got)
	}
	if provider.calls != 3 {
		t.Fatalf("每次都应读取: %d", provider.calls)
	}
}
