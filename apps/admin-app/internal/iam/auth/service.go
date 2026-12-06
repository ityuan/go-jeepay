package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"golang.org/x/crypto/bcrypt"
)

const (
	验证码有效期秒数  int64 = 60
	登录令牌有效期秒数 int64 = 7200
)

var mobilePattern = regexp.MustCompile(`^1[0-9]{10}$`)

// Config 是运营平台或商户平台独立的认证配置。
type Config struct {
	SystemType string
	JWTSecret  string
}

// Service 实现原 Jeepay 的验证码、账号密码、角色权限和 iToken 流程。
type Service struct {
	repo  Repository
	cache Cache
	cfg   Config
}

func NewService(repo Repository, cache Cache, cfg Config) (*Service, error) {
	if repo == nil || cache == nil {
		return nil, errors.New("认证服务依赖不能为空")
	}
	if cfg.SystemType != SystemManager && cfg.SystemType != SystemMerchant {
		return nil, fmt.Errorf("不支持的系统类型：%s", cfg.SystemType)
	}
	if len(cfg.JWTSecret) < 32 {
		return nil, errors.New("JWT 密钥长度至少为 32 字节")
	}
	return &Service{repo: repo, cache: cache, cfg: cfg}, nil
}

// GenerateCaptcha 生成原 Jeepay 登录页所需的验证码数据，并缓存 60 秒。
func (s *Service) GenerateCaptcha(ctx context.Context) (CaptchaData, error) {
	code, err := randomCode(4)
	if err != nil {
		return CaptchaData{}, fmt.Errorf("生成验证码失败：%w", err)
	}
	token, err := randomUUID()
	if err != nil {
		return CaptchaData{}, fmt.Errorf("生成验证码令牌失败：%w", err)
	}
	if err := s.cache.Set(ctx, captchaKeyPrefix+token, code, 验证码有效期秒数); err != nil {
		return CaptchaData{}, fmt.Errorf("保存验证码失败：%w", err)
	}
	return CaptchaData{
		ImageBase64Data: captchaSVGDataURI(code),
		VerifyCodeToken: token,
		ExpireTime:      验证码有效期秒数,
	}, nil
}

// Login 按原版 Vue 的 Base64 参数和 Java AuthService 规则完成登录。
func (s *Service) Login(ctx context.Context, input LoginInput) (string, error) {
	account, err := decodeBase64(input.Account)
	if err != nil || strings.TrimSpace(account) == "" {
		return "", &BusinessError{Message: "用户名/密码错误！"}
	}
	password, err := decodeBase64(input.Password)
	if err != nil || password == "" {
		return "", &BusinessError{Message: "用户名/密码错误！"}
	}
	verifyCode, err := decodeBase64(input.VerifyCode)
	if err != nil || verifyCode == "" {
		return "", &BusinessError{Message: "验证码有误！"}
	}
	verifyToken, err := decodeBase64(input.VerifyCodeKey)
	if err != nil || verifyToken == "" {
		return "", &BusinessError{Message: "验证码有误！"}
	}

	captchaKey := captchaKeyPrefix + verifyToken
	cachedCode, err := s.cache.Get(ctx, captchaKey)
	if err != nil || !strings.EqualFold(cachedCode, verifyCode) {
		return "", &BusinessError{Message: "验证码有误！"}
	}

	identityType := IdentityUsername
	if mobilePattern.MatchString(account) {
		identityType = IdentityMobile
	}
	authRecord, err := s.repo.FindAuth(ctx, account, identityType, s.cfg.SystemType)
	if errors.Is(err, ErrNotFound) {
		return "", &BusinessError{Message: "用户名/密码错误！"}
	}
	if err != nil {
		return "", fmt.Errorf("查询用户认证信息失败：%w", err)
	}

	user, err := s.repo.FindUser(ctx, authRecord.UserID, s.cfg.SystemType)
	if errors.Is(err, ErrNotFound) {
		return "", &BusinessError{Message: "用户名/密码错误！"}
	}
	if err != nil {
		return "", fmt.Errorf("查询用户信息失败：%w", err)
	}
	// 原商户平台先检查所属商户是否存在，再检查用户状态和商户状态。
	var merchantState int8
	if s.cfg.SystemType == SystemMerchant {
		merchantState, err = s.repo.FindMerchantState(ctx, user.BelongInfoID)
		if errors.Is(err, ErrNotFound) {
			return "", &BusinessError{Message: "所属商户为空，请联系管理员！"}
		}
		if err != nil {
			return "", fmt.Errorf("查询商户状态失败：%w", err)
		}
	}
	if user.State != 1 {
		return "", &BusinessError{Message: "用户状态不可登录，请联系管理员！"}
	}
	if s.cfg.SystemType == SystemMerchant && merchantState != 1 {
		return "", &BusinessError{Message: "商户状态停用，请联系管理员！"}
	}

	if err := bcrypt.CompareHashAndPassword([]byte(authRecord.Credential), []byte(password)); err != nil {
		return "", &BusinessError{Message: "用户名/密码错误！"}
	}

	// 原版 AuthService 要求普通用户至少拥有一个左侧菜单权限。
	if user.IsAdmin != 1 {
		hasMenu, err := s.repo.HasLeftMenu(ctx, user.SysUserID, s.cfg.SystemType)
		if err != nil {
			return "", fmt.Errorf("检查菜单权限失败：%w", err)
		}
		if !hasMenu {
			return "", &BusinessError{Message: "当前用户未分配任何菜单权限，请联系管理员进行分配后再登录！"}
		}
	}

	roles, err := s.repo.ListRoles(ctx, user.SysUserID)
	if err != nil {
		return "", fmt.Errorf("查询用户角色失败：%w", err)
	}
	entitlementIDs, err := s.repo.ListEntitlementIDs(ctx, user.SysUserID, user.IsAdmin == 1, s.cfg.SystemType)
	if err != nil {
		return "", fmt.Errorf("查询用户权限失败：%w", err)
	}
	authorities := make([]string, 0, len(roles)+len(entitlementIDs))
	authorities = append(authorities, roles...)
	authorities = append(authorities, entitlementIDs...)

	cacheKeyID, err := randomUUID()
	if err != nil {
		return "", fmt.Errorf("生成登录会话标识失败：%w", err)
	}
	cacheKey := fmt.Sprintf("%s%d_%s", tokenKeyPrefix, user.SysUserID, cacheKeyID)
	session := Session{
		User:           user,
		Authorities:    authorities,
		EntitlementIDs: entitlementIDs,
		CacheKey:       cacheKey,
	}

	// 原 Jeepay JWT 使用 HS512，Claims 为 sysUserId、created、cacheKey，不设置 JWT exp。
	token := jwt.NewWithClaims(jwt.SigningMethodHS512, jwt.MapClaims{
		"sysUserId": user.SysUserID,
		"created":   time.Now().UnixMilli(),
		"cacheKey":  cacheKey,
	})
	signedToken, err := token.SignedString([]byte(s.cfg.JWTSecret))
	if err != nil {
		return "", fmt.Errorf("生成登录令牌失败：%w", err)
	}
	sessionJSON, err := json.Marshal(session)
	if err != nil {
		return "", fmt.Errorf("序列化登录会话失败：%w", err)
	}
	if err := s.cache.Set(ctx, cacheKey, string(sessionJSON), 登录令牌有效期秒数); err != nil {
		return "", fmt.Errorf("保存登录会话失败：%w", err)
	}
	// Java 在认证服务成功返回后才删除验证码。
	if err := s.cache.Delete(ctx, captchaKey); err != nil {
		_ = s.cache.Delete(ctx, cacheKey)
		return "", fmt.Errorf("删除已使用验证码失败：%w", err)
	}
	return signedToken, nil
}

// AuthenticateToken 验证 HS512 JWT，并从 Redis 读取会话；有效请求续期两小时。
func (s *Service) AuthenticateToken(ctx context.Context, signedToken string) (*Session, error) {
	if strings.TrimSpace(signedToken) == "" {
		return nil, ErrUnauthorized
	}
	parsed, err := jwt.Parse(signedToken, func(token *jwt.Token) (interface{}, error) {
		if token.Method != jwt.SigningMethodHS512 {
			return nil, ErrUnauthorized
		}
		return []byte(s.cfg.JWTSecret), nil
	})
	if err != nil || parsed == nil || !parsed.Valid {
		return nil, ErrUnauthorized
	}
	claims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		return nil, ErrUnauthorized
	}
	cacheKey, ok := claims["cacheKey"].(string)
	if !ok || cacheKey == "" {
		return nil, ErrUnauthorized
	}
	userID, ok := claimInt64(claims["sysUserId"])
	if !ok {
		return nil, ErrUnauthorized
	}

	sessionJSON, err := s.cache.Get(ctx, cacheKey)
	if err != nil {
		return nil, ErrUnauthorized
	}
	var session Session
	if err := json.Unmarshal([]byte(sessionJSON), &session); err != nil {
		_ = s.cache.Delete(ctx, cacheKey)
		return nil, ErrUnauthorized
	}
	if session.CacheKey != cacheKey || session.User.SysUserID != userID || session.User.SysType != s.cfg.SystemType {
		return nil, ErrUnauthorized
	}
	if err := s.cache.Expire(ctx, cacheKey, 登录令牌有效期秒数); err != nil {
		return nil, fmt.Errorf("续期登录会话失败：%w", err)
	}
	return &session, nil
}

// RefreshSession 将更新后的当前用户信息写回原 Redis 会话。
func (s *Service) RefreshSession(ctx context.Context, session *Session) error {
	if session == nil || session.CacheKey == "" || session.User.SysType != s.cfg.SystemType {
		return ErrUnauthorized
	}
	value, err := json.Marshal(session)
	if err != nil {
		return fmt.Errorf("序列化登录会话失败：%w", err)
	}
	return s.cache.Set(ctx, session.CacheKey, string(value), 登录令牌有效期秒数)
}

// ChangePassword 按原版当前用户接口校验旧密码并重置全部登录认证凭证。
func (s *Service) ChangePassword(ctx context.Context, session *Session, originalPassword, newPassword string) error {
	if session == nil || session.User.SysType != s.cfg.SystemType {
		return ErrUnauthorized
	}
	if originalPassword == "" || newPassword == "" {
		return &BusinessError{Message: "原密码和新密码不能为空！"}
	}
	credential, err := s.repo.FindPasswordCredential(ctx, session.User.SysUserID, s.cfg.SystemType)
	if errors.Is(err, ErrNotFound) {
		return &BusinessError{Message: "原密码验证失败！"}
	}
	if err != nil {
		return fmt.Errorf("查询当前用户密码凭证失败：%w", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(credential), []byte(originalPassword)); err != nil {
		return &BusinessError{Message: "原密码验证失败！"}
	}
	if originalPassword == newPassword {
		return &BusinessError{Message: "新密码与原密码不能相同！"}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("生成新密码凭证失败：%w", err)
	}
	if err := s.repo.UpdatePasswordCredential(ctx, session.User.SysUserID, s.cfg.SystemType, string(hash)); err != nil {
		return fmt.Errorf("更新当前用户密码凭证失败：%w", err)
	}
	return s.RevokeUserSessions(ctx, session.User.SysUserID)
}

// Logout 删除当前 iToken 会话。
func (s *Service) Logout(ctx context.Context, session *Session) error {
	if session == nil || session.CacheKey == "" || session.User.SysType != s.cfg.SystemType {
		return ErrUnauthorized
	}
	return s.cache.Delete(ctx, session.CacheKey)
}

// RevokeUserSessions 立即撤销指定用户的全部 Redis iToken 会话。
func (s *Service) RevokeUserSessions(ctx context.Context, userID int64) error {
	prefix := fmt.Sprintf("%s%d_", tokenKeyPrefix, userID)
	return s.cache.DeleteByPrefix(ctx, prefix)
}

// CurrentUser 返回原版 /api/current/user 使用的用户字段及菜单树。
func (s *Service) CurrentUser(ctx context.Context, session *Session) (map[string]interface{}, error) {
	if session == nil || session.User.SysType != s.cfg.SystemType {
		return nil, ErrUnauthorized
	}
	menus, err := s.repo.ListMenus(ctx, session.EntitlementIDs, s.cfg.SystemType)
	if err != nil {
		return nil, fmt.Errorf("查询用户菜单失败：%w", err)
	}
	userJSON, err := json.Marshal(session.User)
	if err != nil {
		return nil, fmt.Errorf("序列化用户信息失败：%w", err)
	}
	var result map[string]interface{}
	if err := json.Unmarshal(userJSON, &result); err != nil {
		return nil, fmt.Errorf("转换用户信息失败：%w", err)
	}
	result["entIdList"] = session.Authorities
	result["allMenuRouteTree"] = BuildMenuTree(menus)
	return result, nil
}

func decodeBase64(value string) (string, error) {
	encodings := []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	}
	for _, encoding := range encodings {
		decoded, err := encoding.DecodeString(value)
		if err == nil {
			return string(decoded), nil
		}
	}
	return "", errors.New("Base64 参数格式错误")
}

func claimInt64(value interface{}) (int64, bool) {
	switch number := value.(type) {
	case float64:
		return int64(number), number >= 0
	case json.Number:
		result, err := number.Int64()
		return result, err == nil
	case int64:
		return number, true
	case int:
		return int64(number), true
	default:
		return 0, false
	}
}

func randomUUID() (string, error) {
	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}

func randomCode(length int) (string, error) {
	const alphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	var result strings.Builder
	for i := 0; i < length; i++ {
		index, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			return "", err
		}
		result.WriteByte(alphabet[index.Int64()])
	}
	return result.String(), nil
}

func captchaSVGDataURI(code string) string {
	var svg strings.Builder
	svg.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="137" height="40" viewBox="0 0 137 40"><rect width="137" height="40" fill="#f5f7fa"/>`)
	for i := 0; i < 7; i++ {
		x1, y1 := randomInt(137), randomInt(40)
		x2, y2 := randomInt(137), randomInt(40)
		svg.WriteString(fmt.Sprintf(`<path d="M%d %d L%d %d" stroke="#789abc" stroke-width="1" opacity=".55"/>`,
			x1, y1, x2, y2))
	}
	for index, char := range code {
		yOffset := randomInt(7)
		rotation := randomInt(17)
		svg.WriteString(fmt.Sprintf(`<text x="%d" y="%d" font-family="Arial,sans-serif" font-size="25" font-weight="bold" fill="#253858" transform="rotate(%d %d 27)">%c</text>`,
			12+index*31, 29+yOffset-3, rotation-8, 12+index*31, char))
	}
	svg.WriteString("</svg>")
	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg.String()))
}

func randomInt(max int64) int64 {
	if max <= 0 {
		return 0
	}
	value, err := rand.Int(rand.Reader, big.NewInt(max))
	if err != nil {
		return 0
	}
	return value.Int64()
}
