package settings

import (
	"context"
	"testing"
	"time"
)

func TestExportMasksSecretsAndKeepsTypes(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	for key, raw := range map[string]string{
		"queue.max_concurrent_builds": `4`,
		"cleaner.interval":            `"5m"`,
		"admin.oidc.client_secret":    `"shh"`,
	} {
		if _, err := store.DB.Exec(`INSERT INTO kv(key,value) VALUES(?,?)`, key, []byte(raw)); err != nil {
			t.Fatal(err)
		}
	}
	values, err := Export(ctx, store.DB)
	if err != nil {
		t.Fatal(err)
	}
	if values["queue.max_concurrent_builds"] != 4 {
		t.Errorf("int 应还原为 int: %#v", values["queue.max_concurrent_builds"])
	}
	if values["cleaner.interval"] != 5*time.Minute {
		t.Errorf("duration 应还原: %#v", values["cleaner.interval"])
	}
	if values["admin.oidc.client_secret"] != "<已设置>" {
		t.Errorf("secret 应掩码: %#v", values["admin.oidc.client_secret"])
	}
	if _, ok := values["admin.oidc.issuer"]; ok {
		t.Error("未设置的非 secret 键不应导出")
	}

	fresh, err := Export(ctx, testStore(t).DB)
	if err != nil {
		t.Fatal(err)
	}
	if fresh["admin.oidc.client_secret"] != "<未设置>" {
		t.Errorf("未设置的 secret 应标记: %#v", fresh["admin.oidc.client_secret"])
	}
}
