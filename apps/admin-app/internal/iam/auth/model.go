package auth

import (
	"context"
	"errors"
)

const (
	// 系统类型与原 Jeepay 保持一致。
	SystemManager  = "MGR"
	SystemMerchant = "MCH"

	// 登录认证类型与原 Jeepay CS.AUTH_TYPE 保持一致。
	IdentityUsername int8 = 1
	IdentityMobile   int8 = 2

	captchaKeyPrefix = "img_code_"
	tokenKeyPrefix   = "TOKEN_"
)

var (
	ErrNotFound     = errors.New("记录不存在")
	ErrCacheMiss    = errors.New("缓存记录不存在")
	ErrUnauthorized = errors.New("身份凭证无效")
)

// BusinessError 表示需要按原 Jeepay 业务响应格式返回的错误。
type BusinessError struct {
	Message string
}

func (e *BusinessError) Error() string {
	return e.Message
}

// AuthRecord 对应 t_sys_user_auth 中用于账号密码登录的字段。
type AuthRecord struct {
	UserID     int64
	Credential string
}

// User 对应原系统 t_sys_user 表的登录用户字段。
type User struct {
	SysUserID     int64  `json:"sysUserId"`
	LoginUsername string `json:"loginUsername"`
	Realname      string `json:"realname"`
	Telphone      string `json:"telphone"`
	Sex           int8   `json:"sex"`
	AvatarURL     string `json:"avatarUrl"`
	UserNo        string `json:"userNo"`
	IsAdmin       int8   `json:"isAdmin"`
	State         int8   `json:"state"`
	SysType       string `json:"sysType"`
	BelongInfoID  string `json:"belongInfoId"`
	CreatedAt     int64  `json:"createdAt"`
	UpdatedAt     int64  `json:"updatedAt"`
}

// Menu 对应原系统 t_sys_entitlement 表中的菜单字段。
type Menu struct {
	EntID         string  `json:"entId"`
	EntName       string  `json:"entName"`
	MenuIcon      string  `json:"menuIcon"`
	MenuURI       string  `json:"menuUri"`
	ComponentName string  `json:"componentName"`
	EntType       string  `json:"entType"`
	QuickJump     int8    `json:"quickJump"`
	State         int8    `json:"state"`
	PID           string  `json:"pid"`
	EntSort       int     `json:"entSort"`
	SysType       string  `json:"sysType"`
	CreatedAt     int64   `json:"createdAt"`
	UpdatedAt     int64   `json:"updatedAt"`
	Children      []*Menu `json:"children,omitempty"`
}

// Session 是写入 Redis 的登录态。密码凭证不会写入登录态缓存。
type Session struct {
	User           User     `json:"sysUser"`
	Authorities    []string `json:"authorities"`
	EntitlementIDs []string `json:"entitlementIds"`
	CacheKey       string   `json:"cacheKey"`
}

// LoginInput 与原 Vue 登录请求字段保持一致。
type LoginInput struct {
	Account       string `json:"ia"`
	Password      string `json:"ip"`
	VerifyCode    string `json:"vc"`
	VerifyCodeKey string `json:"vt"`
}

// CaptchaData 与原 Vue 图片验证码响应字段保持一致。
type CaptchaData struct {
	ImageBase64Data string `json:"imageBase64Data"`
	VerifyCodeToken string `json:"vercodeToken"`
	ExpireTime      int64  `json:"expireTime"`
}

// Repository 封装登录、角色和菜单查询，SQL 实现只访问 admin-app 所有的管理数据。
type Repository interface {
	FindAuth(ctx context.Context, identifier string, identityType int8, sysType string) (AuthRecord, error)
	FindPasswordCredential(ctx context.Context, userID int64, sysType string) (string, error)
	UpdatePasswordCredential(ctx context.Context, userID int64, sysType, credential string) error
	FindUser(ctx context.Context, userID int64, sysType string) (User, error)
	HasLeftMenu(ctx context.Context, userID int64, sysType string) (bool, error)
	FindMerchantState(ctx context.Context, merchantNo string) (int8, error)
	ListRoles(ctx context.Context, userID int64) ([]string, error)
	ListEntitlementIDs(ctx context.Context, userID int64, isAdmin bool, sysType string) ([]string, error)
	ListMenus(ctx context.Context, entitlementIDs []string, sysType string) ([]Menu, error)
}

// Cache 是登录验证码及 iToken 会话使用的 Redis 最小接口。
type Cache interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key, value string, ttl int64) error
	Delete(ctx context.Context, key string) error
	Expire(ctx context.Context, key string, ttl int64) error
	DeleteByPrefix(ctx context.Context, prefix string) error
}
