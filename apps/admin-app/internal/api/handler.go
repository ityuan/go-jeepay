package api

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/ityuan/go-jeepay/apps/admin-app/internal/iam/auth"
	"github.com/ityuan/go-jeepay/apps/admin-app/internal/iam/management"
	jeepay "github.com/ityuan/go-jeepay/pkg/compat/jeepay"
	"github.com/zeromicro/go-zero/rest"
)

// Handler 注册与原 Jeepay 前端兼容的认证和 IAM 管理接口。
type Handler struct {
	service    *auth.Service
	management *management.Service
}

func NewHandler(service *auth.Service, managementService *management.Service) *Handler {
	return &Handler{service: service, management: managementService}
}

func (h *Handler) Routes() []rest.Route {
	return []rest.Route{
		{Method: http.MethodGet, Path: "/api/anon/auth/vercode", Handler: h.vercode},
		{Method: http.MethodPost, Path: "/api/anon/auth/validate", Handler: h.validate},
		{Method: http.MethodGet, Path: "/api/current/user", Handler: h.currentUser},
		{Method: http.MethodPut, Path: "/api/current/user", Handler: h.updateCurrentUser},
		{Method: http.MethodPut, Path: "/api/current/modifyPwd", Handler: h.modifyCurrentPassword},
		{Method: http.MethodPost, Path: "/api/current/logout", Handler: h.logout},

		{Method: http.MethodGet, Path: "/api/sysUsers", Handler: h.listUsers},
		{Method: http.MethodGet, Path: "/api/sysUsers/:recordId", Handler: h.getUser},
		{Method: http.MethodPost, Path: "/api/sysUsers", Handler: h.createUser},
		{Method: http.MethodPut, Path: "/api/sysUsers/:recordId", Handler: h.updateUser},
		{Method: http.MethodDelete, Path: "/api/sysUsers/:recordId", Handler: h.deleteUser},

		{Method: http.MethodGet, Path: "/api/sysRoles", Handler: h.listRoles},
		{Method: http.MethodGet, Path: "/api/sysRoles/:recordId", Handler: h.getRole},
		{Method: http.MethodPost, Path: "/api/sysRoles", Handler: h.createRole},
		{Method: http.MethodPut, Path: "/api/sysRoles/:recordId", Handler: h.updateRole},
		{Method: http.MethodDelete, Path: "/api/sysRoles/:recordId", Handler: h.deleteRole},

		{Method: http.MethodGet, Path: "/api/sysUserRoleRelas", Handler: h.listUserRoles},
		{Method: http.MethodPost, Path: "/api/sysUserRoleRelas/relas/:sysUserId", Handler: h.setUserRoles},
		{Method: http.MethodGet, Path: "/api/sysRoleEntRelas", Handler: h.listRoleEntitlements},
		{Method: http.MethodPost, Path: "/api/sysRoleEntRelas/relas/:roleId", Handler: h.setRoleEntitlements},

		{Method: http.MethodGet, Path: "/api/sysEnts/showTree", Handler: h.showEntitlementTree},
		{Method: http.MethodGet, Path: "/api/sysEnts/bySysType", Handler: h.getEntitlement},
		{Method: http.MethodPut, Path: "/api/sysEnts/:entId", Handler: h.updateEntitlement},
	}
}

func (h *Handler) vercode(w http.ResponseWriter, r *http.Request) {
	result, err := h.service.GenerateCaptcha(r.Context())
	if err != nil {
		writeResponse(w, http.StatusOK, jeepay.Fail(jeepay.CodeSystemError, "系统繁忙，请稍后重试！"))
		return
	}
	writeResponse(w, http.StatusOK, jeepay.OK(result))
}

func (h *Handler) validate(w http.ResponseWriter, r *http.Request) {
	var input auth.LoginInput
	if err := decodeLoginInput(r, &input); err != nil {
		writeResponse(w, http.StatusOK, jeepay.CustomFail("请求参数错误！"))
		return
	}
	token, err := h.service.Login(r.Context(), input)
	if err != nil {
		var businessError *auth.BusinessError
		if errors.As(err, &businessError) {
			writeResponse(w, http.StatusOK, jeepay.CustomFail(businessError.Message))
			return
		}
		writeResponse(w, http.StatusOK, jeepay.Fail(jeepay.CodeSystemError, "系统繁忙，请稍后重试！"))
		return
	}
	writeResponse(w, http.StatusOK, jeepay.OK(map[string]string{"iToken": token}))
}

func (h *Handler) currentUser(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireSession(w, r)
	if !ok {
		return
	}
	user, err := h.service.CurrentUser(r.Context(), session)
	if err != nil {
		h.writeManagementError(w, err)
		return
	}
	writeResponse(w, http.StatusOK, jeepay.OK(user))
}

func (h *Handler) updateCurrentUser(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireSession(w, r)
	if !ok {
		return
	}
	var input management.CurrentUserUpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		h.writeManagementError(w, &management.BusinessError{Message: "请求参数格式错误！"})
		return
	}
	user, err := h.management.UpdateCurrentUser(r.Context(), session, input)
	if err != nil {
		h.writeManagementError(w, err)
		return
	}
	session.User = user
	if err := h.service.RefreshSession(r.Context(), session); err != nil {
		h.writeManagementError(w, err)
		return
	}
	writeResponse(w, http.StatusOK, jeepay.OK(nil))
}

func (h *Handler) modifyCurrentPassword(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireSession(w, r)
	if !ok {
		return
	}
	var input struct {
		OriginalPwd string `json:"originalPwd"`
		ConfirmPwd  string `json:"confirmPwd"`
		RecordID    int64  `json:"recordId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		h.writeManagementError(w, &management.BusinessError{Message: "请求参数格式错误！"})
		return
	}
	originalPassword, err := decodeBase64Value(input.OriginalPwd)
	if err != nil {
		h.writeManagementError(w, &auth.BusinessError{Message: "原密码格式错误！"})
		return
	}
	newPassword, err := decodeBase64Value(input.ConfirmPwd)
	if err != nil {
		h.writeManagementError(w, &auth.BusinessError{Message: "新密码格式错误！"})
		return
	}
	if err := h.service.ChangePassword(r.Context(), session, originalPassword, newPassword); err != nil {
		h.writeManagementError(w, err)
		return
	}
	writeResponse(w, http.StatusOK, jeepay.OK(nil))
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireSession(w, r)
	if !ok {
		return
	}
	if err := h.service.Logout(r.Context(), session); err != nil {
		h.writeManagementError(w, err)
		return
	}
	writeResponse(w, http.StatusOK, jeepay.OK(nil))
}

func (h *Handler) listUsers(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requirePermission(w, r, "ENT_UR_USER_LIST")
	if !ok {
		return
	}
	filter := management.UserFilter{
		PageRequest: management.PageRequest{PageNumber: queryInt(r, "pageNumber", 1), PageSize: queryInt(r, "pageSize", 10)},
		SysUserID:   queryInt64(r, "sysUserId"),
		Realname:    r.URL.Query().Get("realname"),
	}
	result, err := h.management.ListUsers(r.Context(), session, filter)
	if err != nil {
		h.writeManagementError(w, err)
		return
	}
	writeResponse(w, http.StatusOK, jeepay.OK(result))
}

func (h *Handler) getUser(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requirePermission(w, r, "ENT_UR_USER_EDIT")
	if !ok {
		return
	}
	userID, err := pathInt64(r)
	if err != nil {
		h.writeManagementError(w, &management.BusinessError{Message: "用户ID格式错误！"})
		return
	}
	result, err := h.management.GetUser(r.Context(), session, userID)
	if err != nil {
		h.writeManagementError(w, err)
		return
	}
	writeResponse(w, http.StatusOK, jeepay.OK(result))
}

func (h *Handler) createUser(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requirePermission(w, r, "ENT_UR_USER_ADD")
	if !ok {
		return
	}
	var input management.UserCreateRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		h.writeManagementError(w, &management.BusinessError{Message: "请求参数格式错误！"})
		return
	}
	if _, err := h.management.CreateUser(r.Context(), session, input); err != nil {
		h.writeManagementError(w, err)
		return
	}
	writeResponse(w, http.StatusOK, jeepay.OK(nil))
}

func (h *Handler) updateUser(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requirePermission(w, r, "ENT_UR_USER_EDIT")
	if !ok {
		return
	}
	userID, err := pathInt64(r)
	if err != nil {
		h.writeManagementError(w, &management.BusinessError{Message: "用户ID格式错误！"})
		return
	}
	var input management.UserUpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		h.writeManagementError(w, &management.BusinessError{Message: "请求参数格式错误！"})
		return
	}
	if err := h.management.UpdateUser(r.Context(), session, userID, input); err != nil {
		h.writeManagementError(w, err)
		return
	}
	if shouldRevokeUser(input) {
		if err := h.service.RevokeUserSessions(r.Context(), userID); err != nil {
			h.writeManagementError(w, err)
			return
		}
	}
	writeResponse(w, http.StatusOK, jeepay.OK(nil))
}

func (h *Handler) deleteUser(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requirePermission(w, r, "ENT_UR_USER_DELETE")
	if !ok {
		return
	}
	userID, err := pathInt64(r)
	if err != nil {
		h.writeManagementError(w, &management.BusinessError{Message: "用户ID格式错误！"})
		return
	}
	if err := h.management.DeleteUser(r.Context(), session, userID); err != nil {
		h.writeManagementError(w, err)
		return
	}
	if err := h.service.RevokeUserSessions(r.Context(), userID); err != nil {
		h.writeManagementError(w, err)
		return
	}
	writeResponse(w, http.StatusOK, jeepay.OK(nil))
}

func (h *Handler) listRoles(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireAnyPermission(w, r, "ENT_UR_ROLE_LIST", "ENT_UR_USER_UPD_ROLE")
	if !ok {
		return
	}
	filter := management.RoleFilter{
		PageRequest: management.PageRequest{PageNumber: queryInt(r, "pageNumber", 1), PageSize: queryInt(r, "pageSize", 10)},
		RoleID:      r.URL.Query().Get("roleId"),
		RoleName:    r.URL.Query().Get("roleName"),
	}
	result, err := h.management.ListRoles(r.Context(), session, filter)
	if err != nil {
		h.writeManagementError(w, err)
		return
	}
	writeResponse(w, http.StatusOK, jeepay.OK(result))
}

func (h *Handler) getRole(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requirePermission(w, r, "ENT_UR_ROLE_EDIT")
	if !ok {
		return
	}
	result, err := h.management.GetRole(r.Context(), session, pathLast(r))
	if err != nil {
		h.writeManagementError(w, err)
		return
	}
	writeResponse(w, http.StatusOK, jeepay.OK(result))
}

func (h *Handler) createRole(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requirePermission(w, r, "ENT_UR_ROLE_ADD")
	if !ok {
		return
	}
	var input management.RoleWriteRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		h.writeManagementError(w, &management.BusinessError{Message: "请求参数格式错误！"})
		return
	}
	_, err := h.management.CreateRole(r.Context(), session, input, hasAuthority(session, "ENT_UR_ROLE_DIST"))
	if err != nil {
		h.writeManagementError(w, err)
		return
	}
	writeResponse(w, http.StatusOK, jeepay.OK(nil))
}

func (h *Handler) updateRole(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requirePermission(w, r, "ENT_UR_ROLE_EDIT")
	if !ok {
		return
	}
	var input management.RoleWriteRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		h.writeManagementError(w, &management.BusinessError{Message: "请求参数格式错误！"})
		return
	}
	userIDs, err := h.management.UpdateRole(r.Context(), session, pathLast(r), input, hasAuthority(session, "ENT_UR_ROLE_DIST"))
	if err != nil {
		h.writeManagementError(w, err)
		return
	}
	if err := h.revokeUsers(r, userIDs); err != nil {
		h.writeManagementError(w, err)
		return
	}
	writeResponse(w, http.StatusOK, jeepay.OK(nil))
}

func (h *Handler) deleteRole(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requirePermission(w, r, "ENT_UR_ROLE_DEL")
	if !ok {
		return
	}
	if err := h.management.DeleteRole(r.Context(), session, pathLast(r)); err != nil {
		h.writeManagementError(w, err)
		return
	}
	writeResponse(w, http.StatusOK, jeepay.OK(nil))
}

func (h *Handler) listUserRoles(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requirePermission(w, r, "ENT_UR_USER_UPD_ROLE")
	if !ok {
		return
	}
	var userID *int64
	if raw := r.URL.Query().Get("userId"); raw != "" {
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			h.writeManagementError(w, &management.BusinessError{Message: "用户ID格式错误！"})
			return
		}
		userID = &value
	}
	result, err := h.management.ListUserRoles(r.Context(), session, userID, pageRequest(r))
	if err != nil {
		h.writeManagementError(w, err)
		return
	}
	writeResponse(w, http.StatusOK, jeepay.OK(result))
}

func (h *Handler) setUserRoles(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requirePermission(w, r, "ENT_UR_USER_UPD_ROLE")
	if !ok {
		return
	}
	userID, err := strconv.ParseInt(pathLast(r), 10, 64)
	if err != nil {
		h.writeManagementError(w, &management.BusinessError{Message: "用户ID格式错误！"})
		return
	}
	var input struct {
		RoleIDListStr string `json:"roleIdListStr"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input.RoleIDListStr == "" {
		h.writeManagementError(w, &management.BusinessError{Message: "角色集合格式错误！"})
		return
	}
	var roleIDs []string
	if err := json.Unmarshal([]byte(input.RoleIDListStr), &roleIDs); err != nil {
		h.writeManagementError(w, &management.BusinessError{Message: "角色集合格式错误！"})
		return
	}
	if err := h.management.SetUserRoles(r.Context(), session, userID, roleIDs); err != nil {
		h.writeManagementError(w, err)
		return
	}
	if err := h.service.RevokeUserSessions(r.Context(), userID); err != nil {
		h.writeManagementError(w, err)
		return
	}
	writeResponse(w, http.StatusOK, jeepay.OK(nil))
}

func (h *Handler) listRoleEntitlements(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireRoleEntitlementListPermission(w, r)
	if !ok {
		return
	}
	var roleID *string
	if raw := r.URL.Query().Get("roleId"); raw != "" {
		roleID = &raw
	}
	result, err := h.management.ListRoleEntitlements(r.Context(), session, roleID, pageRequest(r))
	if err != nil {
		h.writeManagementError(w, err)
		return
	}
	writeResponse(w, http.StatusOK, jeepay.OK(result))
}

func (h *Handler) setRoleEntitlements(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requirePermission(w, r, "ENT_UR_ROLE_DIST")
	if !ok {
		return
	}
	var input struct {
		EntIDListStr string `json:"entIdListStr"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input.EntIDListStr == "" {
		h.writeManagementError(w, &management.BusinessError{Message: "权限集合格式错误！"})
		return
	}
	var entIDs []string
	if err := json.Unmarshal([]byte(input.EntIDListStr), &entIDs); err != nil {
		h.writeManagementError(w, &management.BusinessError{Message: "权限集合格式错误！"})
		return
	}
	userIDs, err := h.management.SetRoleEntitlements(r.Context(), session, pathLast(r), entIDs)
	if err != nil {
		h.writeManagementError(w, err)
		return
	}
	if err := h.revokeUsers(r, userIDs); err != nil {
		h.writeManagementError(w, err)
		return
	}
	writeResponse(w, http.StatusOK, jeepay.OK(nil))
}

func (h *Handler) showEntitlementTree(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireAnyPermission(w, r, "ENT_UR_ROLE_ENT_LIST", "ENT_UR_ROLE_DIST")
	if !ok {
		return
	}
	result, err := h.management.ShowEntitlementTree(r.Context(), session, r.URL.Query().Get("sysType"))
	if err != nil {
		h.writeManagementError(w, err)
		return
	}
	writeResponse(w, http.StatusOK, jeepay.OK(result))
}

func (h *Handler) getEntitlement(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireSession(w, r)
	if !ok {
		return
	}
	if session.User.SysType == auth.SystemMerchant {
		if !hasAnyAuthority(session, "ENT_UR_ROLE_ENT_LIST", "ENT_UR_ROLE_DIST") {
			writeResponse(w, http.StatusForbidden, jeepay.CustomFail("无权访问或操作该功能！"))
			return
		}
	} else if !hasAuthority(session, "ENT_UR_ROLE_ENT_LIST") {
		writeResponse(w, http.StatusForbidden, jeepay.CustomFail("无权访问或操作该功能！"))
		return
	}
	result, err := h.management.GetEntitlement(
		r.Context(), session, r.URL.Query().Get("entId"), r.URL.Query().Get("sysType"),
	)
	if err != nil {
		h.writeManagementError(w, err)
		return
	}
	writeResponse(w, http.StatusOK, jeepay.OK(result))
}

func (h *Handler) updateEntitlement(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requirePermission(w, r, "ENT_UR_ROLE_ENT_EDIT")
	if !ok {
		return
	}
	var input management.EntitlementUpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		h.writeManagementError(w, &management.BusinessError{Message: "请求参数格式错误！"})
		return
	}
	if err := h.management.UpdateEntitlement(r.Context(), session, pathLast(r), input); err != nil {
		h.writeManagementError(w, err)
		return
	}
	writeResponse(w, http.StatusOK, jeepay.OK(nil))
}

func (h *Handler) requireSession(w http.ResponseWriter, r *http.Request) (*auth.Session, bool) {
	token := strings.TrimSpace(r.Header.Get("iToken"))
	if token == "" {
		token = strings.TrimSpace(r.URL.Query().Get("iToken"))
	}
	session, err := h.service.AuthenticateToken(r.Context(), token)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return nil, false
	}
	return session, true
}

func (h *Handler) requirePermission(w http.ResponseWriter, r *http.Request, permission string) (*auth.Session, bool) {
	return h.requireAnyPermission(w, r, permission)
}

func (h *Handler) requireAnyPermission(w http.ResponseWriter, r *http.Request, permissions ...string) (*auth.Session, bool) {
	session, ok := h.requireSession(w, r)
	if !ok {
		return nil, false
	}
	if !hasAnyAuthority(session, permissions...) {
		writeResponse(w, http.StatusForbidden, jeepay.CustomFail("无权访问或操作该功能！"))
		return nil, false
	}
	return session, true
}

func (h *Handler) requireRoleEntitlementListPermission(w http.ResponseWriter, r *http.Request) (*auth.Session, bool) {
	session, ok := h.requireSession(w, r)
	if !ok {
		return nil, false
	}
	if session.User.SysType == auth.SystemManager {
		if hasAnyAuthority(session, "ENT_UR_ROLE_ADD", "ENT_UR_ROLE_DIST") {
			return session, true
		}
	} else if hasAuthority(session, "ENT_UR_ROLE_DIST") {
		return session, true
	}
	writeResponse(w, http.StatusForbidden, jeepay.CustomFail("无权访问或操作该功能！"))
	return nil, false
}

func (h *Handler) revokeUsers(r *http.Request, userIDs []int64) error {
	for _, userID := range userIDs {
		if err := h.service.RevokeUserSessions(r.Context(), userID); err != nil {
			return fmt.Errorf("撤销用户 %d 的登录会话：%w", userID, err)
		}
	}
	return nil
}

func (h *Handler) writeManagementError(w http.ResponseWriter, err error) {
	var authBusinessError *auth.BusinessError
	if errors.As(err, &authBusinessError) {
		writeResponse(w, http.StatusOK, jeepay.CustomFail(authBusinessError.Message))
		return
	}
	var businessError *management.BusinessError
	if errors.As(err, &businessError) {
		writeResponse(w, http.StatusOK, jeepay.CustomFail(businessError.Message))
		return
	}
	if errors.Is(err, auth.ErrNotFound) {
		writeResponse(w, http.StatusOK, jeepay.CustomFail("记录不存在！"))
		return
	}
	if errors.Is(err, management.ErrUnauthorized) || errors.Is(err, auth.ErrUnauthorized) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if errors.Is(err, management.ErrForbidden) {
		writeResponse(w, http.StatusForbidden, jeepay.CustomFail("无权操作该资源！"))
		return
	}
	writeResponse(w, http.StatusOK, jeepay.Fail(jeepay.CodeDBError, "数据库操作失败，请稍后重试！"))
}

func hasAnyAuthority(session *auth.Session, permissions ...string) bool {
	for _, permission := range permissions {
		if hasAuthority(session, permission) {
			return true
		}
	}
	return false
}

func hasAuthority(session *auth.Session, permission string) bool {
	if session == nil {
		return false
	}
	for _, authority := range session.Authorities {
		if authority == permission {
			return true
		}
	}
	return false
}

func shouldRevokeUser(input management.UserUpdateRequest) bool {
	if input.ResetPass != nil && *input.ResetPass {
		return true
	}
	if input.State != nil && *input.State == 0 {
		return true
	}
	return input.IsAdmin != nil
}

func pageRequest(r *http.Request) management.PageRequest {
	return management.PageRequest{
		PageNumber: queryInt(r, "pageNumber", 1),
		PageSize:   queryInt(r, "pageSize", 10),
	}
}

func queryInt(r *http.Request, key string, fallback int) int {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return value
}

func queryInt64(r *http.Request, key string) int64 {
	value, _ := strconv.ParseInt(r.URL.Query().Get(key), 10, 64)
	return value
}

func pathInt64(r *http.Request) (int64, error) {
	return strconv.ParseInt(pathLast(r), 10, 64)
}

func pathLast(r *http.Request) string {
	path := strings.Trim(r.URL.Path, "/")
	parts := strings.Split(path, "/")
	if len(parts) == 0 {
		return ""
	}
	return parts[len(parts)-1]
}

func decodeBase64Value(value string) (string, error) {
	for _, encoding := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		decoded, err := encoding.DecodeString(value)
		if err == nil {
			return string(decoded), nil
		}
	}
	return "", errors.New("Base64 参数格式错误")
}

func decodeLoginInput(r *http.Request, input *auth.LoginInput) error {
	contentType := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(contentType, "application/x-www-form-urlencoded") ||
		strings.Contains(contentType, "multipart/form-data") {
		if err := r.ParseForm(); err != nil {
			return err
		}
		input.Account = r.Form.Get("ia")
		input.Password = r.Form.Get("ip")
		input.VerifyCode = r.Form.Get("vc")
		input.VerifyCodeKey = r.Form.Get("vt")
		return nil
	}
	decoder := json.NewDecoder(r.Body)
	return decoder.Decode(input)
}

func writeResponse(w http.ResponseWriter, status int, response jeepay.APIResponse) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(response)
}
