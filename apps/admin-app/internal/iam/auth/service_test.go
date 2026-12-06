package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/golang-jwt/jwt/v4"
	"golang.org/x/crypto/bcrypt"
)

type memoryCache struct {
	values map[string]string
}

func newMemoryCache() *memoryCache {
	return &memoryCache{values: make(map[string]string)}
}

func (c *memoryCache) Get(_ context.Context, key string) (string, error) {
	value, ok := c.values[key]
	if !ok {
		return "", ErrCacheMiss
	}
	return value, nil
}

func (c *memoryCache) Set(_ context.Context, key, value string, _ int64) error {
	c.values[key] = value
	return nil
}

func (c *memoryCache) Delete(_ context.Context, key string) error {
	delete(c.values, key)
	return nil
}

func (c *memoryCache) Expire(_ context.Context, key string, _ int64) error {
	if _, ok := c.values[key]; !ok {
		return ErrCacheMiss
	}
	return nil
}

func (c *memoryCache) DeleteByPrefix(_ context.Context, prefix string) error {
	for key := range c.values {
		if strings.HasPrefix(key, prefix) {
			delete(c.values, key)
		}
	}
	return nil
}

type fakeRepository struct {
	authRecord         AuthRecord
	user               User
	hasMenu            bool
	merchantState      int8
	roles              []string
	entitlementIDs     []string
	menus              []Menu
	authErr            error
	userErr            error
	menuErr            error
	seenIdentityType   int8
	seenIdentifier     string
	seenSystemType     string
	passwordCredential string
}

func (r *fakeRepository) FindAuth(_ context.Context, identifier string, identityType int8, sysType string) (AuthRecord, error) {
	r.seenIdentityType = identityType
	r.seenIdentifier = identifier
	r.seenSystemType = sysType
	if r.authErr != nil {
		return AuthRecord{}, r.authErr
	}
	return r.authRecord, nil
}

func (r *fakeRepository) FindPasswordCredential(context.Context, int64, string) (string, error) {
	if r.passwordCredential != "" {
		return r.passwordCredential, nil
	}
	return r.authRecord.Credential, nil
}
func (r *fakeRepository) UpdatePasswordCredential(_ context.Context, _ int64, _, credential string) error {
	r.passwordCredential = credential
	return nil
}
func (r *fakeRepository) FindUser(context.Context, int64, string) (User, error) {
	if r.userErr != nil {
		return User{}, r.userErr
	}
	return r.user, nil
}
func (r *fakeRepository) HasLeftMenu(context.Context, int64, string) (bool, error) {
	return r.hasMenu, nil
}
func (r *fakeRepository) FindMerchantState(context.Context, string) (int8, error) {
	return r.merchantState, nil
}
func (r *fakeRepository) ListRoles(context.Context, int64) ([]string, error) {
	return r.roles, nil
}
func (r *fakeRepository) ListEntitlementIDs(context.Context, int64, bool, string) ([]string, error) {
	return r.entitlementIDs, nil
}
func (r *fakeRepository) ListMenus(context.Context, []string, string) ([]Menu, error) {
	if r.menuErr != nil {
		return nil, r.menuErr
	}
	return r.menus, nil
}

func newTestService(t *testing.T, systemType string, repo *fakeRepository, cache *memoryCache) *Service {
	t.Helper()
	service, err := NewService(repo, cache, Config{
		SystemType: systemType,
		JWTSecret:  strings.Repeat("j", 64),
	})
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func encoded(value string) string {
	return base64.StdEncoding.EncodeToString([]byte(value))
}

func testLoginInput(account, code, token string) LoginInput {
	return LoginInput{
		Account:       encoded(account),
		Password:      encoded("correct-password"),
		VerifyCode:    encoded(code),
		VerifyCodeKey: encoded(token),
	}
}

func TestLoginCreatesLegacyHS512TokenAndRedisSession(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("correct-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	cache := newMemoryCache()
	repo := &fakeRepository{
		authRecord: AuthRecord{UserID: 100001, Credential: string(hash)},
		user: User{
			SysUserID: 100001, LoginUsername: "operator", Realname: "运营人员",
			IsAdmin: 1, State: 1, SysType: SystemManager, BelongInfoID: "0",
		},
		roles:          []string{"ROLE_SUPER"},
		entitlementIDs: []string{"ENT_HOME"},
	}
	service := newTestService(t, SystemManager, repo, cache)
	if err := cache.Set(context.Background(), captchaKeyPrefix+"captcha-token", "ABCD", 验证码有效期秒数); err != nil {
		t.Fatal(err)
	}

	signedToken, err := service.Login(context.Background(), testLoginInput("operator", "abcd", "captcha-token"))
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	parsed, err := jwt.Parse(signedToken, func(token *jwt.Token) (interface{}, error) {
		if token.Method != jwt.SigningMethodHS512 {
			t.Fatalf("JWT 算法 = %v，期望 HS512", token.Method.Alg())
		}
		return []byte(strings.Repeat("j", 64)), nil
	})
	if err != nil || !parsed.Valid {
		t.Fatalf("JWT 无法验证：%v", err)
	}
	claims := parsed.Claims.(jwt.MapClaims)
	cacheKey, ok := claims["cacheKey"].(string)
	if !ok || !strings.HasPrefix(cacheKey, "TOKEN_100001_") {
		t.Fatalf("cacheKey 不符合原版格式：%v", claims["cacheKey"])
	}
	if _, exists := cache.values[captchaKeyPrefix+"captcha-token"]; exists {
		t.Fatal("登录成功后验证码缓存应被删除")
	}
	var stored Session
	if err := json.Unmarshal([]byte(cache.values[cacheKey]), &stored); err != nil {
		t.Fatal(err)
	}
	if stored.User.SysUserID != 100001 || stored.CacheKey != cacheKey {
		t.Fatalf("Redis 登录态不正确：%+v", stored)
	}
}

func TestLoginUsesLegacyMobileIdentityType(t *testing.T) {
	hash, _ := bcrypt.GenerateFromPassword([]byte("correct-password"), bcrypt.MinCost)
	cache := newMemoryCache()
	repo := &fakeRepository{
		authRecord: AuthRecord{UserID: 100010, Credential: string(hash)},
		user:       User{SysUserID: 100010, State: 1, IsAdmin: 1, SysType: SystemManager},
	}
	service := newTestService(t, SystemManager, repo, cache)
	_ = cache.Set(context.Background(), captchaKeyPrefix+"captcha-token", "ABCD", 验证码有效期秒数)

	_, err := service.Login(context.Background(), testLoginInput("12345678901", "ABCD", "captcha-token"))
	if err != nil {
		t.Fatal(err)
	}
	if repo.seenIdentityType != IdentityMobile || repo.seenIdentifier != "12345678901" || repo.seenSystemType != SystemManager {
		t.Fatalf("手机号登录查询参数不符合 Java RegKit：type=%d identifier=%s system=%s",
			repo.seenIdentityType, repo.seenIdentifier, repo.seenSystemType)
	}
}

func TestLoginRejectsWrongCaptcha(t *testing.T) {
	cache := newMemoryCache()
	repo := &fakeRepository{}
	service := newTestService(t, SystemManager, repo, cache)
	_ = cache.Set(context.Background(), captchaKeyPrefix+"captcha-token", "ABCD", 验证码有效期秒数)

	_, err := service.Login(context.Background(), testLoginInput("operator", "WRONG", "captcha-token"))
	var businessError *BusinessError
	if !errors.As(err, &businessError) || businessError.Message != "验证码有误！" {
		t.Fatalf("错误 = %v，期望验证码业务错误", err)
	}
}

func TestLoginRejectsNormalUserWithoutLeftMenu(t *testing.T) {
	hash, _ := bcrypt.GenerateFromPassword([]byte("correct-password"), bcrypt.MinCost)
	cache := newMemoryCache()
	repo := &fakeRepository{
		authRecord: AuthRecord{UserID: 100002, Credential: string(hash)},
		user:       User{SysUserID: 100002, State: 1, SysType: SystemManager},
		hasMenu:    false,
	}
	service := newTestService(t, SystemManager, repo, cache)
	_ = cache.Set(context.Background(), captchaKeyPrefix+"captcha-token", "ABCD", 验证码有效期秒数)

	_, err := service.Login(context.Background(), testLoginInput("operator", "ABCD", "captcha-token"))
	var businessError *BusinessError
	if !errors.As(err, &businessError) || !strings.Contains(businessError.Message, "未分配任何菜单权限") {
		t.Fatalf("错误 = %v，期望菜单权限校验失败", err)
	}
}

func TestMerchantLoginRejectsDisabledMerchant(t *testing.T) {
	hash, _ := bcrypt.GenerateFromPassword([]byte("correct-password"), bcrypt.MinCost)
	cache := newMemoryCache()
	repo := &fakeRepository{
		authRecord:    AuthRecord{UserID: 100003, Credential: string(hash)},
		user:          User{SysUserID: 100003, State: 1, IsAdmin: 1, SysType: SystemMerchant, BelongInfoID: "M1001"},
		merchantState: 0,
	}
	service := newTestService(t, SystemMerchant, repo, cache)
	_ = cache.Set(context.Background(), captchaKeyPrefix+"captcha-token", "ABCD", 验证码有效期秒数)

	_, err := service.Login(context.Background(), testLoginInput("operator", "ABCD", "captcha-token"))
	var businessError *BusinessError
	if !errors.As(err, &businessError) || businessError.Message != "商户状态停用，请联系管理员！" {
		t.Fatalf("错误 = %v，期望商户停用错误", err)
	}
}

func TestAuthenticateTokenChecksSystemTypeAndBuildsMenuTree(t *testing.T) {
	hash, _ := bcrypt.GenerateFromPassword([]byte("correct-password"), bcrypt.MinCost)
	cache := newMemoryCache()
	repo := &fakeRepository{
		authRecord: AuthRecord{UserID: 100004, Credential: string(hash)},
		user:       User{SysUserID: 100004, State: 1, IsAdmin: 1, SysType: SystemManager},
		roles:      []string{"ROLE_SUPER"}, entitlementIDs: []string{"ENT_ROOT", "ENT_CHILD"},
		menus: []Menu{
			{EntID: "ENT_CHILD", PID: "ENT_ROOT", EntSort: 2},
			{EntID: "ENT_ROOT", PID: "0", EntSort: 1},
		},
	}
	service := newTestService(t, SystemManager, repo, cache)
	_ = cache.Set(context.Background(), captchaKeyPrefix+"captcha-token", "ABCD", 验证码有效期秒数)
	token, err := service.Login(context.Background(), testLoginInput("operator", "ABCD", "captcha-token"))
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.AuthenticateToken(context.Background(), token)
	if err != nil {
		t.Fatal(err)
	}
	user, err := service.CurrentUser(context.Background(), session)
	if err != nil {
		t.Fatal(err)
	}
	tree := user["allMenuRouteTree"].([]*Menu)
	if len(tree) != 1 || tree[0].EntID != "ENT_ROOT" || len(tree[0].Children) != 1 || tree[0].Children[0].EntID != "ENT_CHILD" {
		t.Fatalf("菜单树不正确：%+v", tree)
	}

	merchantService := newTestService(t, SystemMerchant, repo, cache)
	if _, err := merchantService.AuthenticateToken(context.Background(), token); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("跨系统令牌错误 = %v，期望 ErrUnauthorized", err)
	}
}

func TestChangePasswordUpdatesCredentialAndRevokesSessions(t *testing.T) {
	oldPassword := "original-test-password"
	newPassword := "changed-test-password"
	hash, err := bcrypt.GenerateFromPassword([]byte(oldPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	repo := &fakeRepository{
		authRecord:         AuthRecord{Credential: string(hash)},
		passwordCredential: string(hash),
	}
	cache := newMemoryCache()
	service := newTestService(t, SystemManager, repo, cache)
	session := &Session{
		User:     User{SysUserID: 100099, SysType: SystemManager},
		CacheKey: tokenKeyPrefix + "100099_session",
	}
	if err := cache.Set(context.Background(), session.CacheKey, "session", 登录令牌有效期秒数); err != nil {
		t.Fatal(err)
	}
	if err := service.ChangePassword(context.Background(), session, oldPassword, newPassword); err != nil {
		t.Fatal(err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(repo.passwordCredential), []byte(newPassword)); err != nil {
		t.Fatalf("密码凭证没有更新：%v", err)
	}
	if _, exists := cache.values[session.CacheKey]; exists {
		t.Fatal("修改密码后必须撤销原 iToken 会话")
	}
}

func TestChangePasswordRejectsWrongOriginalPassword(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("original-test-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	repo := &fakeRepository{
		authRecord:         AuthRecord{Credential: string(hash)},
		passwordCredential: string(hash),
	}
	service := newTestService(t, SystemManager, repo, newMemoryCache())
	session := &Session{User: User{SysUserID: 100098, SysType: SystemManager}}
	err = service.ChangePassword(context.Background(), session, "wrong-test-password", "changed-test-password")
	var businessError *BusinessError
	if !errors.As(err, &businessError) || businessError.Message != "原密码验证失败！" {
		t.Fatalf("错误 = %v，期望原密码验证失败", err)
	}
}
