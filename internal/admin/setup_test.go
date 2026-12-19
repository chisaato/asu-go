package admin

import (
	"context"
	"errors"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestSetupFirstUser(t *testing.T) {
	ctx := context.Background()
	database, _ := setupTestDB(t)
	store := NewAuthStore(database.DB)

	has, err := store.HasUsers(ctx)
	if err != nil || has {
		t.Fatalf("空库应需要初始化: %v %v", has, err)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.CreateFirstUser(ctx, "admin", string(hash)); err != nil {
		t.Fatal(err)
	}
	has, err = store.HasUsers(ctx)
	if err != nil || !has {
		t.Fatalf("初始化后应已有用户: %v %v", has, err)
	}

	if err := store.CreateFirstUser(ctx, "second", string(hash)); !errors.Is(err, ErrSetupClosed) {
		t.Fatalf("已有用户后应关闭 OOBE: %v", err)
	}
}
