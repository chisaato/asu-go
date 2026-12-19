package runtime

import (
	"context"
	"errors"
	"testing"

	"go.uber.org/zap"
)

type fakeRuntimeSettings struct {
	value RuntimeValues
	err   error
	calls int
}

func (f *fakeRuntimeSettings) RuntimeSettings(context.Context) (RuntimeValues, error) {
	f.calls++
	return f.value, f.err
}

func TestRuntimeValuesReadPerCall(t *testing.T) {
	provider := &fakeRuntimeSettings{value: RuntimeValues{MemoryLimit: 200, CPUs: 2, PullPolicy: "always"}}
	e := &engine{opts: Options{Logger: zap.NewNop(), MemoryLimit: 100, CPUs: 1, PullPolicy: "missing", Settings: provider}}
	if values := e.runtimeValues(context.Background()); values.MemoryLimit != 200 || values.CPUs != 2 || values.PullPolicy != "always" {
		t.Fatalf("应使用 provider 值: %+v", values)
	}
	provider.value = RuntimeValues{MemoryLimit: 300, CPUs: 4, PullPolicy: "never"}
	if values := e.runtimeValues(context.Background()); values.MemoryLimit != 300 || values.CPUs != 4 || values.PullPolicy != "never" {
		t.Fatalf("应读取最新值: %+v", values)
	}
	provider.err = errors.New("boom")
	if values := e.runtimeValues(context.Background()); values.MemoryLimit != 100 || values.CPUs != 1 || values.PullPolicy != "missing" {
		t.Fatalf("读取失败应回退: %+v", values)
	}
	if provider.calls != 3 {
		t.Fatalf("每次都应读取: %d", provider.calls)
	}
}
