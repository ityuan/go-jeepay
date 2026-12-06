package management

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/ityuan/go-jeepay/apps/admin-app/internal/iam/auth"
	"golang.org/x/crypto/bcrypt"
)

const (
	defaultUserPassword = "jeepay666"
	managerScopeID      = "0"
)

var (
	ErrUnauthorized = errors.New("身份凭证无效")
	ErrForbidden    = errors.New("无权操作该资源")
)

// BusinessError 表示需要返回给原版 Vue 的业务错误。
type BusinessError struct {
	Message string
}

func (e *BusinessError) Error() string {
	return e.Message
}

// Service 实现运营平台和商户平台共用的用户、角色、菜单管理业务。
type Service struct {
	repo       Repository
	systemType string
}

func NewService(repo Repository, systemType string) (*Service, error) {
	if repo == nil {
		return nil, errors.New("IAM 管理仓储不能为空")
	}
	if systemType != auth.SystemManager && systemType != auth.SystemMerchant {
		return nil, fmt.Errorf("不支持的系统类型：%s", systemType)
	}
	return &Service{repo: repo, systemType: systemType}, nil
}

func (s *Service) scope(session *auth.Session) (string, error) {
	if session == nil || session.User.SysType != s.systemType {
		return "", ErrUnauthorized
	}
	if s.systemType == auth.SystemManager {
		return managerScopeID, nil
	}
	if strings.TrimSpace(session.User.BelongInfoID) == "" || session.User.BelongInfoID == managerScopeID {
		return "", ErrForbidden
	}
	return session.User.BelongInfoID, nil
}

func (s *Service) ListUsers(ctx context.Context, session *auth.Session, filter UserFilter) (Page[auth.User], error) {
	scope, err := s.scope(session)
	if err != nil {
		return Page[auth.User]{}, err
	}
	return s.repo.ListUsers(ctx, s.systemType, scope, filter)
}

func (s *Service) GetUser(ctx context.Context, session *auth.Session, userID int64) (auth.User, error) {
	scope, err := s.scope(session)
	if err != nil {
		return auth.User{}, err
	}
	return s.repo.GetUser(ctx, userID, s.systemType, scope)
}

func (s *Service) CreateUser(ctx context.Context, session *auth.Session, input UserCreateRequest) (int64, error) {
	scope, err := s.scope(session)
	if err != nil {
		return 0, err
	}
	if strings.TrimSpace(input.LoginUsername) == "" {
		return 0, businessError("登录用户名不能为空！")
	}
	if strings.TrimSpace(input.Realname) == "" {
		return 0, businessError("姓名不能为空！")
	}
	if strings.TrimSpace(input.Telphone) == "" {
		return 0, businessError("手机号不能为空！")
	}
	if input.Sex == nil {
		return 0, businessError("性别不能为空！")
	}
	if strings.TrimSpace(input.UserNo) == "" {
		return 0, businessError("员工编号不能为空！")
	}

	isAdmin := input.IsAdmin
	if s.systemType == auth.SystemMerchant {
		// 原商户 Controller 创建操作员时始终强制普通用户。
		isAdmin = 0
	}
	avatar := "https://jeequan.oss-cn-beijing.aliyuncs.com/jeepay/img/defava_m.png"
	if *input.Sex == 2 {
		avatar = "https://jeequan.oss-cn-beijing.aliyuncs.com/jeepay/img/defava_f.png"
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(defaultUserPassword), bcrypt.DefaultCost)
	if err != nil {
		return 0, fmt.Errorf("生成默认密码凭证失败：%w", err)
	}
	salt, err := randomHex(3)
	if err != nil {
		return 0, fmt.Errorf("生成认证盐值失败：%w", err)
	}
	user := auth.User{
		LoginUsername: strings.TrimSpace(input.LoginUsername),
		Realname:      strings.TrimSpace(input.Realname),
		Telphone:      strings.TrimSpace(input.Telphone),
		Sex:           *input.Sex,
		AvatarURL:     avatar,
		UserNo:        strings.TrimSpace(input.UserNo),
		IsAdmin:       isAdmin,
		State:         input.State,
		SysType:       s.systemType,
		BelongInfoID:  scope,
	}
	return s.repo.CreateUser(ctx, user, string(passwordHash), salt)
}


func (s *Service) UpdateCurrentUser(ctx context.Context, session *auth.Session, input CurrentUserUpdateRequest) (auth.User, error) {
	scope, err := s.scope(session)
	if err != nil {
		return auth.User{}, err
	}
	update := UserUpdate{
		AvatarURL: input.AvatarURL,
		Realname:  input.Realname,
		Sex:       input.Sex,
	}
	if update.AvatarURL != nil && strings.TrimSpace(*update.AvatarURL) == "" {
		update.AvatarURL = nil
	}
	if update.Realname != nil && strings.TrimSpace(*update.Realname) == "" {
		update.Realname = nil
	}
	if err := s.repo.UpdateUser(ctx, session.User.SysUserID, s.systemType, scope, update, ""); err != nil {
		return auth.User{}, err
	}
	return s.repo.GetUser(ctx, session.User.SysUserID, s.systemType, scope)
}

func (s *Service) UpdateUser(ctx context.Context, session *auth.Session, userID int64, input UserUpdateRequest) error {
	scope, err := s.scope(session)
	if err != nil {
		return err
	}
	if userID == session.User.SysUserID && input.State != nil && *input.State == 0 {
		return businessError("系统不允许禁用当前登陆用户！")
	}
	if s.systemType == auth.SystemMerchant && session.User.IsAdmin != 1 {
		disabledAdmin := int8(0)
		input.IsAdmin = &disabledAdmin
	}
	update := UserUpdate{
		LoginUsername: input.LoginUsername,
		Realname:      input.Realname,
		Telphone:      input.Telphone,
		AvatarURL:     input.AvatarURL,
		Sex:           input.Sex,
		UserNo:        input.UserNo,
		IsAdmin:       input.IsAdmin,
		State:         input.State,
	}
	var passwordHash string
	if input.ResetPass != nil && *input.ResetPass {
		password := defaultUserPassword
		if input.DefaultPass != nil && !*input.DefaultPass {
			decoded, err := decodeBase64(input.ConfirmPwd)
			if err != nil || decoded == "" {
				return businessError("新密码不能为空或格式错误！")
			}
			password = decoded
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return fmt.Errorf("生成新密码凭证失败：%w", err)
		}
		passwordHash = string(hash)
	}
	return s.repo.UpdateUser(ctx, userID, s.systemType, scope, update, passwordHash)
}

func (s *Service) DeleteUser(ctx context.Context, session *auth.Session, userID int64) error {
	scope, err := s.scope(session)
	if err != nil {
		return err
	}
	if userID == session.User.SysUserID {
		return businessError("系统不允许删除当前登陆用户！")
	}
	if s.systemType == auth.SystemMerchant {
		isDefaultAdmin, err := s.repo.IsDefaultMerchantAdmin(ctx, userID, scope)
		if err != nil {
			return err
		}
		if isDefaultAdmin {
			return businessError("系统不允许删除商户默认用户！")
		}
	}
	return s.repo.DeleteUser(ctx, userID, s.systemType, scope)
}

func (s *Service) ListRoles(ctx context.Context, session *auth.Session, filter RoleFilter) (Page[Role], error) {
	scope, err := s.scope(session)
	if err != nil {
		return Page[Role]{}, err
	}
	return s.repo.ListManagedRoles(ctx, s.systemType, scope, filter)
}

func (s *Service) GetRole(ctx context.Context, session *auth.Session, roleID string) (Role, error) {
	scope, err := s.scope(session)
	if err != nil {
		return Role{}, err
	}
	return s.repo.GetRole(ctx, roleID, s.systemType, scope)
}

func (s *Service) CreateRole(ctx context.Context, session *auth.Session, input RoleWriteRequest, canAssignEntitlements bool) (string, error) {
	scope, err := s.scope(session)
	if err != nil {
		return "", err
	}
	roleName := strings.TrimSpace(input.RoleName)
	if roleName == "" {
		return "", businessError("角色名称不能为空！")
	}
	if len([]rune(roleName)) > 32 {
		return "", businessError("角色名称长度不能超过32个字符！")
	}
	roleID, err := randomRoleID()
	if err != nil {
		return "", err
	}
	entIDs, setEntitlements, err := parseEntitlementList(input.EntIDListStr, canAssignEntitlements)
	if err != nil {
		return "", err
	}
	role := Role{RoleID: roleID, RoleName: roleName, SysType: s.systemType, BelongInfoID: scope}
	if err := s.repo.CreateRole(ctx, role, entIDs, setEntitlements); err != nil {
		return "", err
	}
	return roleID, nil
}

func (s *Service) UpdateRole(ctx context.Context, session *auth.Session, roleID string, input RoleWriteRequest, canAssignEntitlements bool) ([]int64, error) {
	scope, err := s.scope(session)
	if err != nil {
		return nil, err
	}
	if input.RoleName != "" && len([]rune(strings.TrimSpace(input.RoleName))) > 32 {
		return nil, businessError("角色名称长度不能超过32个字符！")
	}
	entIDs, setEntitlements, err := parseEntitlementList(input.EntIDListStr, canAssignEntitlements)
	if err != nil {
		return nil, err
	}
	return s.repo.UpdateRole(ctx, roleID, s.systemType, scope, input, entIDs, setEntitlements)
}

func (s *Service) DeleteRole(ctx context.Context, session *auth.Session, roleID string) error {
	scope, err := s.scope(session)
	if err != nil {
		return err
	}
	return s.repo.DeleteRole(ctx, roleID, s.systemType, scope)
}

func (s *Service) ListUserRoles(ctx context.Context, session *auth.Session, userID *int64, page PageRequest) (Page[UserRole], error) {
	scope, err := s.scope(session)
	if err != nil {
		return Page[UserRole]{}, err
	}
	return s.repo.ListUserRoles(ctx, userID, s.systemType, scope, page)
}

func (s *Service) SetUserRoles(ctx context.Context, session *auth.Session, userID int64, roleIDs []string) error {
	scope, err := s.scope(session)
	if err != nil {
		return err
	}
	return s.repo.SetUserRoles(ctx, userID, s.systemType, scope, uniqueStrings(roleIDs))
}

func (s *Service) ListRoleEntitlements(ctx context.Context, session *auth.Session, roleID *string, page PageRequest) (Page[RoleEntitlement], error) {
	scope, err := s.scope(session)
	if err != nil {
		return Page[RoleEntitlement]{}, err
	}
	return s.repo.ListRoleEntitlements(ctx, roleID, s.systemType, scope, page)
}

func (s *Service) SetRoleEntitlements(ctx context.Context, session *auth.Session, roleID string, entIDs []string) ([]int64, error) {
	scope, err := s.scope(session)
	if err != nil {
		return nil, err
	}
	return s.repo.SetRoleEntitlements(ctx, roleID, s.systemType, scope, uniqueStrings(entIDs))
}

func (s *Service) ShowEntitlementTree(ctx context.Context, session *auth.Session, requestedSystemType string) ([]*auth.Menu, error) {
	if _, err := s.scope(session); err != nil {
		return nil, err
	}
	sysType := requestedSystemType
	if s.systemType == auth.SystemMerchant {
		sysType = auth.SystemMerchant
	} else if sysType == "" {
		sysType = auth.SystemManager
	}
	if sysType != auth.SystemManager && sysType != auth.SystemMerchant {
		return nil, businessError("系统类型不正确！")
	}
	menus, err := s.repo.ListEntitlements(ctx, sysType)
	if err != nil {
		return nil, err
	}
	return auth.BuildMenuTree(menus), nil
}

func (s *Service) GetEntitlement(ctx context.Context, session *auth.Session, entID, requestedSystemType string) (auth.Menu, error) {
	if _, err := s.scope(session); err != nil {
		return auth.Menu{}, err
	}
	sysType := requestedSystemType
	if s.systemType == auth.SystemMerchant {
		sysType = auth.SystemMerchant
	}
	if sysType != auth.SystemManager && sysType != auth.SystemMerchant {
		return auth.Menu{}, businessError("系统类型不正确！")
	}
	return s.repo.GetEntitlement(ctx, entID, sysType)
}

func (s *Service) UpdateEntitlement(ctx context.Context, session *auth.Session, entID string, input EntitlementUpdateRequest) error {
	if _, err := s.scope(session); err != nil {
		return err
	}
	sysType := input.SysType
	if s.systemType == auth.SystemMerchant {
		sysType = auth.SystemMerchant
	}
	if sysType != auth.SystemManager && sysType != auth.SystemMerchant {
		return businessError("系统类型不正确！")
	}
	if input.EntName != nil && strings.TrimSpace(*input.EntName) == "" {
		return businessError("权限名称不能为空！")
	}
	return s.repo.UpdateEntitlement(ctx, entID, sysType, input)
}

func parseEntitlementList(raw string, allowed bool) ([]string, bool, error) {
	if !allowed || raw == "" {
		return nil, false, nil
	}
	var values []string
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		return nil, false, businessError("权限集合格式错误！")
	}
	return uniqueStrings(values), true, nil
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func businessError(message string) error {
	return &BusinessError{Message: message}
}

func randomRoleID() (string, error) {
	value, err := randomHex(3)
	if err != nil {
		return "", err
	}
	return "ROLE_" + value, nil
}

func randomHex(size int) (string, error) {
	value := make([]byte, size)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return strings.ToUpper(hex.EncodeToString(value)), nil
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
