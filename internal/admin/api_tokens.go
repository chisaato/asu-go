package admin

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	logging "github.com/chisaato/asu-go/internal/logcontext"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// ErrAPITokenNotFound 表示令牌不存在、已撤销或不属于当前用户。
var ErrAPITokenNotFound = errors.New("API Token 不存在")

// APIToken 是可公开的 Token 元数据；明文只在创建时返回一次，数据库只存 SHA-256。
type APIToken struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
}

// APITokenPrefix 是数据库管理的管理 API Token 的固定前缀，便于与 JWT 区分。
const APITokenPrefix = "asu_"

// 时间列按迁移定义以 RFC3339Nano 文本存储。
func formatTokenTime(value time.Time) string { return value.UTC().Format(time.RFC3339Nano) }

func parseTokenTime(value sql.NullString) (*time.Time, error) {
	if !value.Valid || value.String == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, value.String)
	if err != nil {
		return nil, fmt.Errorf("解析时间 %q: %w", value.String, err)
	}
	parsed = parsed.UTC()
	return &parsed, nil
}

func nullableTokenTime(value *time.Time) any {
	if value == nil {
		return nil
	}
	return formatTokenTime(*value)
}

// CreateAPIToken 生成一个新 Token，返回仅此一次的明文与可公开元数据。
func (s *AuthStore) CreateAPIToken(ctx context.Context, userID, name string, expiresAt *time.Time) (string, APIToken, error) {
	if s.db == nil {
		return "", APIToken{}, errors.New("认证数据库未初始化")
	}
	if strings.TrimSpace(userID) == "" {
		return "", APIToken{}, errors.New("用户 ID 不得为空")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return "", APIToken{}, errors.New("token 名称不得为空")
	}
	now := time.Now().UTC()
	plaintext := APITokenPrefix + GenerateSecureToken()
	prefix := plaintext
	if len(prefix) > 12 {
		prefix = prefix[:12]
	}
	token := APIToken{ID: generateUUID(), Name: name, Prefix: prefix, CreatedAt: now, ExpiresAt: expiresAt}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO admin_api_tokens (id, user_id, name, token_hash, token_prefix, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?);`,
		token.ID, userID, name, HashToken(plaintext), prefix, formatTokenTime(now), nullableTokenTime(expiresAt))
	if err != nil {
		return "", APIToken{}, fmt.Errorf("创建 API Token: %w", err)
	}
	return plaintext, token, nil
}

// ListAPITokens 返回用户的 Token 元数据，不含明文与哈希。
func (s *AuthStore) ListAPITokens(ctx context.Context, userID string) ([]APIToken, error) {
	if s.db == nil {
		return nil, errors.New("认证数据库未初始化")
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, token_prefix, created_at, last_used_at, expires_at, revoked_at
		FROM admin_api_tokens WHERE user_id = ? ORDER BY created_at DESC, id;`, userID)
	if err != nil {
		return nil, fmt.Errorf("查询 API Token: %w", err)
	}
	defer func() { _ = rows.Close() }()
	tokens := []APIToken{}
	for rows.Next() {
		var token APIToken
		var created string
		var lastUsed, expires, revoked sql.NullString
		if err := rows.Scan(&token.ID, &token.Name, &token.Prefix, &created, &lastUsed, &expires, &revoked); err != nil {
			return nil, fmt.Errorf("读取 API Token: %w", err)
		}
		if token.CreatedAt, err = time.Parse(time.RFC3339Nano, created); err != nil {
			return nil, fmt.Errorf("解析创建时间 %q: %w", created, err)
		}
		token.CreatedAt = token.CreatedAt.UTC()
		if token.LastUsedAt, err = parseTokenTime(lastUsed); err != nil {
			return nil, err
		}
		if token.ExpiresAt, err = parseTokenTime(expires); err != nil {
			return nil, err
		}
		if token.RevokedAt, err = parseTokenTime(revoked); err != nil {
			return nil, err
		}
		tokens = append(tokens, token)
	}
	return tokens, rows.Err()
}

// RevokeAPIToken 撤销属于该用户的 Token；已撤销或不存在时返回 ErrAPITokenNotFound。
func (s *AuthStore) RevokeAPIToken(ctx context.Context, userID, id string) error {
	if s.db == nil {
		return errors.New("认证数据库未初始化")
	}
	result, err := s.db.ExecContext(ctx, `
		UPDATE admin_api_tokens SET revoked_at = ?
		WHERE id = ? AND user_id = ? AND revoked_at IS NULL;`,
		formatTokenTime(time.Now().UTC()), id, userID)
	if err != nil {
		return fmt.Errorf("撤销 API Token: %w", err)
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return ErrAPITokenNotFound
	}
	return nil
}

// FindAPIToken 按哈希查找有效 Token，并刷新最后使用时间。
// ok=false 表示不存在、已撤销、已过期或用户被禁用，不是错误。
func (s *AuthStore) FindAPIToken(ctx context.Context, hash string) (userID, username, role string, ok bool, err error) {
	if s.db == nil {
		return "", "", "", false, errors.New("认证数据库未初始化")
	}
	now := time.Now().UTC()
	var id string
	var expiresAt, revokedAt, disabledAt sql.NullString
	err = s.db.QueryRowContext(ctx, `
		SELECT t.id, t.user_id, u.username, u.role, t.expires_at, t.revoked_at, u.disabled_at
		FROM admin_api_tokens t JOIN admin_users u ON u.id = t.user_id
		WHERE t.token_hash = ?;`, hash).
		Scan(&id, &userID, &username, &role, &expiresAt, &revokedAt, &disabledAt)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", "", false, nil
	}
	if err != nil {
		return "", "", "", false, fmt.Errorf("查询 API Token: %w", err)
	}
	if revokedAt.Valid || disabledAt.Valid {
		return "", "", "", false, nil
	}
	if expiresAt.Valid {
		expires, parseErr := time.Parse(time.RFC3339Nano, expiresAt.String)
		if parseErr != nil {
			return "", "", "", false, fmt.Errorf("解析过期时间 %q: %w", expiresAt.String, parseErr)
		}
		if !now.Before(expires) {
			return "", "", "", false, nil
		}
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE admin_api_tokens SET last_used_at = ? WHERE id = ?;`, formatTokenTime(now), id); err != nil {
		return "", "", "", false, fmt.Errorf("更新 Token 使用时间: %w", err)
	}
	return userID, username, role, true, nil
}

// apiTokenAuth 识别 Authorization: Bearer asu_... 并查库。
func (s *Sessions) apiTokenAuth(r *http.Request) (userID, name, role string, ok bool) {
	parts := strings.Fields(r.Header.Get("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || !strings.HasPrefix(parts[1], APITokenPrefix) || s.store == nil {
		return "", "", "", false
	}
	userID, name, role, ok, err := s.store.FindAPIToken(r.Context(), HashToken(parts[1]))
	if err != nil {
		logging.OrNop(s.logger).Warn("校验 API Token 失败", zap.Error(err))
		return "", "", "", false
	}
	return userID, name, role, ok
}

func (s *Sessions) tokensList(c *gin.Context) {
	userID := c.GetString("admin_user_id")
	if s.store == nil || userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "需要用户身份"})
		return
	}
	tokens, err := s.store.ListAPITokens(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询 Token 失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"tokens": tokens})
}

func (s *Sessions) tokensCreate(c *gin.Context) {
	userID := c.GetString("admin_user_id")
	if s.store == nil || userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "需要用户身份"})
		return
	}
	var input struct {
		Name      string `json:"name"`
		ExpiresAt string `json:"expires_at"`
	}
	if err := c.ShouldBindJSON(&input); err != nil || strings.TrimSpace(input.Name) == "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "Token 名称不得为空"})
		return
	}
	var expiresAt *time.Time
	if input.ExpiresAt != "" {
		parsed, err := time.Parse(time.RFC3339, input.ExpiresAt)
		if err != nil {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "expires_at 必须是 RFC3339 时间"})
			return
		}
		if !parsed.After(time.Now()) {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "expires_at 必须晚于当前时间"})
			return
		}
		expiresAt = &parsed
	}
	plaintext, token, err := s.store.CreateAPIToken(c.Request.Context(), userID, input.Name, expiresAt)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建 Token 失败"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"token":        plaintext,
		"id":           token.ID,
		"name":         token.Name,
		"prefix":       token.Prefix,
		"created_at":   token.CreatedAt,
		"last_used_at": token.LastUsedAt,
		"expires_at":   token.ExpiresAt,
		"revoked_at":   token.RevokedAt,
	})
}

func (s *Sessions) tokensRevoke(c *gin.Context) {
	userID := c.GetString("admin_user_id")
	if s.store == nil || userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "需要用户身份"})
		return
	}
	if err := s.store.RevokeAPIToken(c.Request.Context(), userID, c.Param("id")); err != nil {
		if errors.Is(err, ErrAPITokenNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Token 不存在"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "撤销 Token 失败"})
		return
	}
	c.Status(http.StatusNoContent)
}
