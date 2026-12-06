package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/ityuan/go-jeepay/apps/admin-app/internal/iam/auth"
	"github.com/ityuan/go-jeepay/apps/admin-app/internal/iam/management"
)

func (r *MySQLRepository) ListUserRoles(ctx context.Context, userID *int64, sysType, belongInfoID string, request management.PageRequest) (management.Page[management.UserRole], error) {
	conditions := []string{`EXISTS (
		SELECT 1 FROM t_sys_user u
		WHERE u.sys_user_id = ur.user_id AND u.sys_type = ? AND u.belong_info_id = ?
	)`}
	args := []interface{}{sysType, belongInfoID}
	if userID != nil {
		conditions = append(conditions, "ur.user_id = ?")
		args = append(args, *userID)
	}
	where := strings.Join(conditions, " AND ")
	var total int64
	if err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM t_sys_user_role_rela ur WHERE `+where, args...,
	).Scan(&total); err != nil {
		return management.Page[management.UserRole]{}, fmt.Errorf("统计用户角色关联：%w", err)
	}
	page := normalizePage(request)
	query := `SELECT ur.user_id, ur.role_id
	          FROM t_sys_user_role_rela ur WHERE ` + where + " ORDER BY ur.user_id, ur.role_id"
	queryArgs := append([]interface{}{}, args...)
	if page.PageSize > 0 {
		query += " LIMIT ? OFFSET ?"
		queryArgs = append(queryArgs, page.PageSize, (page.PageNumber-1)*page.PageSize)
	}
	rows, err := r.db.QueryContext(ctx, query, queryArgs...)
	if err != nil {
		return management.Page[management.UserRole]{}, fmt.Errorf("查询用户角色关联：%w", err)
	}
	defer rows.Close()
	records := make([]management.UserRole, 0)
	for rows.Next() {
		var item management.UserRole
		if err := rows.Scan(&item.UserID, &item.RoleID); err != nil {
			return management.Page[management.UserRole]{}, fmt.Errorf("读取用户角色关联：%w", err)
		}
		records = append(records, item)
	}
	if err := rows.Err(); err != nil {
		return management.Page[management.UserRole]{}, err
	}
	return buildPage(records, total, page), nil
}

func (r *MySQLRepository) SetUserRoles(ctx context.Context, userID int64, sysType, belongInfoID string, roleIDs []string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开启用户角色分配事务：%w", err)
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM t_sys_user
		 WHERE sys_user_id = ? AND sys_type = ? AND belong_info_id = ?`,
		userID, sysType, belongInfoID,
	).Scan(&exists); err != nil {
		return fmt.Errorf("检查待分配用户：%w", err)
	}
	if exists == 0 {
		return auth.ErrNotFound
	}
	if err := validateRoles(ctx, tx, sysType, belongInfoID, roleIDs); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM t_sys_user_role_rela WHERE user_id = ?`, userID); err != nil {
		return fmt.Errorf("清除原用户角色：%w", err)
	}
	for _, roleID := range roleIDs {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO t_sys_user_role_rela (user_id, role_id) VALUES (?, ?)`,
			userID, roleID,
		); err != nil {
			return fmt.Errorf("保存用户角色关联：%w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("提交用户角色分配事务：%w", err)
	}
	return nil
}

func (r *MySQLRepository) ListRoleEntitlements(ctx context.Context, roleID *string, sysType, belongInfoID string, request management.PageRequest) (management.Page[management.RoleEntitlement], error) {
	conditions := []string{`EXISTS (
		SELECT 1 FROM t_sys_role r
		WHERE r.role_id = rela.role_id AND r.sys_type = ? AND r.belong_info_id = ?
	)`}
	args := []interface{}{sysType, belongInfoID}
	if roleID != nil {
		conditions = append(conditions, "rela.role_id = ?")
		args = append(args, *roleID)
	}
	where := strings.Join(conditions, " AND ")
	var total int64
	if err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM t_sys_role_ent_rela rela WHERE `+where, args...,
	).Scan(&total); err != nil {
		return management.Page[management.RoleEntitlement]{}, fmt.Errorf("统计角色权限关联：%w", err)
	}
	page := normalizePage(request)
	query := `SELECT rela.role_id, rela.ent_id
	          FROM t_sys_role_ent_rela rela WHERE ` + where + " ORDER BY rela.role_id, rela.ent_id"
	queryArgs := append([]interface{}{}, args...)
	if page.PageSize > 0 {
		query += " LIMIT ? OFFSET ?"
		queryArgs = append(queryArgs, page.PageSize, (page.PageNumber-1)*page.PageSize)
	}
	rows, err := r.db.QueryContext(ctx, query, queryArgs...)
	if err != nil {
		return management.Page[management.RoleEntitlement]{}, fmt.Errorf("查询角色权限关联：%w", err)
	}
	defer rows.Close()
	records := make([]management.RoleEntitlement, 0)
	for rows.Next() {
		var item management.RoleEntitlement
		if err := rows.Scan(&item.RoleID, &item.EntID); err != nil {
			return management.Page[management.RoleEntitlement]{}, fmt.Errorf("读取角色权限关联：%w", err)
		}
		records = append(records, item)
	}
	if err := rows.Err(); err != nil {
		return management.Page[management.RoleEntitlement]{}, err
	}
	return buildPage(records, total, page), nil
}

func (r *MySQLRepository) SetRoleEntitlements(ctx context.Context, roleID, sysType, belongInfoID string, entIDs []string) ([]int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("开启角色权限分配事务：%w", err)
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM t_sys_role
		 WHERE role_id = ? AND sys_type = ? AND belong_info_id = ?`,
		roleID, sysType, belongInfoID,
	).Scan(&exists); err != nil {
		return nil, fmt.Errorf("检查待分配角色：%w", err)
	}
	if exists == 0 {
		return nil, auth.ErrNotFound
	}
	if err := validateEntitlements(ctx, tx, sysType, entIDs); err != nil {
		return nil, err
	}
	if err := replaceRoleEntitlements(ctx, tx, roleID, entIDs); err != nil {
		return nil, err
	}
	users, err := listUsersForRole(ctx, tx, roleID, sysType, belongInfoID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("提交角色权限分配事务：%w", err)
	}
	return users, nil
}

func validateRoles(ctx context.Context, tx *sql.Tx, sysType, belongInfoID string, roleIDs []string) error {
	if len(roleIDs) == 0 {
		return nil
	}
	placeholders := strings.TrimRight(strings.Repeat("?,", len(roleIDs)), ",")
	args := make([]interface{}, 0, len(roleIDs)+2)
	args = append(args, sysType, belongInfoID)
	for _, roleID := range roleIDs {
		args = append(args, roleID)
	}
	var count int
	err := tx.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM t_sys_role
		 WHERE sys_type = ? AND belong_info_id = ? AND role_id IN (`+placeholders+")",
		args...,
	).Scan(&count)
	if err != nil {
		return fmt.Errorf("校验角色归属：%w", err)
	}
	if count != len(roleIDs) {
		return managementBusinessError("包含不属于当前系统或当前商户的角色！")
	}
	return nil
}

func validateEntitlements(ctx context.Context, tx *sql.Tx, sysType string, entIDs []string) error {
	if len(entIDs) == 0 {
		return nil
	}
	placeholders := strings.TrimRight(strings.Repeat("?,", len(entIDs)), ",")
	args := make([]interface{}, 0, len(entIDs)+1)
	args = append(args, sysType)
	for _, entID := range entIDs {
		args = append(args, entID)
	}
	var count int
	err := tx.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM t_sys_entitlement
		 WHERE sys_type = ? AND ent_id IN (`+placeholders+")",
		args...,
	).Scan(&count)
	if err != nil {
		return fmt.Errorf("校验权限归属：%w", err)
	}
	if count != len(entIDs) {
		return managementBusinessError("包含不属于当前系统的菜单权限！")
	}
	return nil
}

func replaceRoleEntitlements(ctx context.Context, tx *sql.Tx, roleID string, entIDs []string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM t_sys_role_ent_rela WHERE role_id = ?`, roleID); err != nil {
		return fmt.Errorf("清除原角色权限：%w", err)
	}
	for _, entID := range entIDs {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO t_sys_role_ent_rela (role_id, ent_id) VALUES (?, ?)`,
			roleID, entID,
		); err != nil {
			return fmt.Errorf("保存角色权限关联：%w", err)
		}
	}
	return nil
}

func listUsersForRole(ctx context.Context, tx *sql.Tx, roleID, sysType, belongInfoID string) ([]int64, error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT DISTINCT ur.user_id
		 FROM t_sys_user_role_rela ur
		 INNER JOIN t_sys_user u ON u.sys_user_id = ur.user_id
		 WHERE ur.role_id = ? AND u.sys_type = ? AND u.belong_info_id = ?`,
		roleID, sysType, belongInfoID,
	)
	if err != nil {
		return nil, fmt.Errorf("查询角色关联用户：%w", err)
	}
	defer rows.Close()
	result := make([]int64, 0)
	for rows.Next() {
		var userID int64
		if err := rows.Scan(&userID); err != nil {
			return nil, fmt.Errorf("读取角色关联用户：%w", err)
		}
		result = append(result, userID)
	}
	return result, rows.Err()
}

type rowScanner interface {
	Scan(dest ...interface{}) error
}

func scanUser(row rowScanner) (auth.User, error) {
	var user auth.User
	var avatarURL, userNo sql.NullString
	var createdAt, updatedAt time.Time
	err := row.Scan(
		&user.SysUserID, &user.LoginUsername, &user.Realname, &user.Telphone, &user.Sex,
		&avatarURL, &userNo, &user.IsAdmin, &user.State, &user.SysType, &user.BelongInfoID,
		&createdAt, &updatedAt,
	)
	if err != nil {
		return auth.User{}, err
	}
	if avatarURL.Valid {
		user.AvatarURL = avatarURL.String
	}
	if userNo.Valid {
		user.UserNo = userNo.String
	}
	user.CreatedAt = createdAt.UnixMilli()
	user.UpdatedAt = updatedAt.UnixMilli()
	return user, nil
}

func normalizePage(request management.PageRequest) management.PageRequest {
	if request.PageNumber < 1 {
		request.PageNumber = 1
	}
	if request.PageSize == 0 || request.PageSize < -1 {
		request.PageSize = 10
	}
	return request
}

func buildPage[T any](records []T, total int64, request management.PageRequest) management.Page[T] {
	current := int64(request.PageNumber)
	hasNext := false
	if request.PageSize > 0 {
		hasNext = int64(request.PageNumber*request.PageSize) < total
	}
	return management.Page[T]{Records: records, Total: total, Current: current, HasNext: hasNext}
}
