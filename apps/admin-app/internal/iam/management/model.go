package management

import (
	"context"

	"github.com/ityuan/go-jeepay/apps/admin-app/internal/iam/auth"
)

// PageRequest 对应原版 Vue 的分页参数。
type PageRequest struct {
	PageNumber int
	PageSize   int
}

// Page 对应原版 ApiPageRes.data。
type Page[T any] struct {
	Records []T   `json:"records"`
	Total   int64 `json:"total"`
	Current int64 `json:"current"`
	HasNext bool  `json:"hasNext"`
}

// UserFilter 是操作员列表的筛选条件。
type UserFilter struct {
	PageRequest
	SysUserID int64
	Realname  string
}

// RoleFilter 是角色列表的筛选条件。
type RoleFilter struct {
	PageRequest
	RoleID   string
	RoleName string
}

// Role 对应原版 t_sys_role。
type Role struct {
	RoleID       string `json:"roleId"`
	RoleName     string `json:"roleName"`
	SysType      string `json:"sysType"`
	BelongInfoID string `json:"belongInfoId"`
	UpdatedAt    int64  `json:"updatedAt"`
}

// UserRole 对应原版 t_sys_user_role_rela。
type UserRole struct {
	UserID int64  `json:"userId"`
	RoleID string `json:"roleId"`
}

// RoleEntitlement 对应原版 t_sys_role_ent_rela。
type RoleEntitlement struct {
	RoleID string `json:"roleId"`
	EntID  string `json:"entId"`
}

// UserCreateRequest 是原版操作员新增接口的请求字段。
type UserCreateRequest struct {
	LoginUsername string `json:"loginUsername"`
	Realname      string `json:"realname"`
	Telphone      string `json:"telphone"`
	Sex           *int8  `json:"sex"`
	UserNo        string `json:"userNo"`
	IsAdmin       int8   `json:"isAdmin"`
	State         int8   `json:"state"`
}

// UserUpdateRequest 是原版操作员修改接口的请求字段。
type UserUpdateRequest struct {
	LoginUsername *string `json:"loginUsername"`
	Realname      *string `json:"realname"`
	Telphone      *string `json:"telphone"`
	AvatarURL     *string `json:"avatarUrl"`
	Sex           *int8   `json:"sex"`
	UserNo        *string `json:"userNo"`
	IsAdmin       *int8   `json:"isAdmin"`
	State         *int8   `json:"state"`
	ResetPass     *bool   `json:"resetPass"`
	DefaultPass   *bool   `json:"defaultPass"`
	ConfirmPwd    string  `json:"confirmPwd"`
}

// UserUpdate 仅包含本次请求明确提交的用户字段。
type UserUpdate struct {
	LoginUsername *string
	Realname      *string
	Telphone      *string
	AvatarURL     *string
	Sex           *int8
	UserNo        *string
	IsAdmin       *int8
	State         *int8
}

// CurrentUserUpdateRequest 对应原版个人资料更新请求。
type CurrentUserUpdateRequest struct {
	AvatarURL *string `json:"avatarUrl"`
	Realname  *string `json:"realname"`
	Sex       *int8   `json:"sex"`
}

// RoleWriteRequest 对应原版新增/修改角色的请求字段。
type RoleWriteRequest struct {
	RoleName     string `json:"roleName"`
	EntIDListStr string `json:"entIdListStr"`
}

// EntitlementUpdateRequest 对应原版菜单权限修改接口。
type EntitlementUpdateRequest struct {
	SysType   string  `json:"sysType"`
	EntName   *string `json:"entName"`
	MenuURI   *string `json:"menuUri"`
	EntSort   *int    `json:"entSort"`
	QuickJump *int8   `json:"quickJump"`
	State     *int8   `json:"state"`
}

// Repository 定义 IAM 管理业务需要的原版表操作。
type Repository interface {
	ListUsers(context.Context, string, string, UserFilter) (Page[auth.User], error)
	GetUser(context.Context, int64, string, string) (auth.User, error)
	CreateUser(context.Context, auth.User, string, string) (int64, error)
	UpdateUser(context.Context, int64, string, string, UserUpdate, string) error
	DeleteUser(context.Context, int64, string, string) error
	IsDefaultMerchantAdmin(context.Context, int64, string) (bool, error)

	ListManagedRoles(context.Context, string, string, RoleFilter) (Page[Role], error)
	GetRole(context.Context, string, string, string) (Role, error)
	CreateRole(context.Context, Role, []string, bool) error
	UpdateRole(context.Context, string, string, string, RoleWriteRequest, []string, bool) ([]int64, error)
	DeleteRole(context.Context, string, string, string) error

	ListUserRoles(context.Context, *int64, string, string, PageRequest) (Page[UserRole], error)
	SetUserRoles(context.Context, int64, string, string, []string) error
	ListRoleEntitlements(context.Context, *string, string, string, PageRequest) (Page[RoleEntitlement], error)
	SetRoleEntitlements(context.Context, string, string, string, []string) ([]int64, error)

	ListEntitlements(context.Context, string) ([]auth.Menu, error)
	GetEntitlement(context.Context, string, string) (auth.Menu, error)
	UpdateEntitlement(context.Context, string, string, EntitlementUpdateRequest) error
}
