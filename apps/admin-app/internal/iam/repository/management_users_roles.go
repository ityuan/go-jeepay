package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	mysql "github.com/go-sql-driver/mysql"
	"github.com/ityuan/go-jeepay/apps/admin-app/internal/iam/auth"
	"github.com/ityuan/go-jeepay/apps/admin-app/internal/iam/management"
)

func (r *MySQLRepository) ListUsers(ctx context.Context, sysType, belongInfoID string, filter management.UserFilter) (management.Page[auth.User], error) {
	conditions := []string{"sys_type = ?", "belong_info_id = ?"}
	args := []interface{}{sysType, belongInfoID}
	if filter.SysUserID > 0 {
		conditions = append(conditions, "sys_user_id = ?")
		args = append(args, filter.SysUserID)
	}
	if strings.TrimSpace(filter.Realname) != "" {
		conditions = append(conditions, "realname LIKE ?")
		args = append(args, "%"+strings.TrimSpace(filter.Realname)+"%")
	}
	where := strings.Join(conditions, " AND ")

	var total int64
	if err := r.db.QueryRowContext(ctx, "SELECT COUNT(1) FROM t_sys_user WHERE "+where, args...).Scan(&total); err != nil {
		return management.Page[auth.User]{}, fmt.Errorf("统计用户列表：%w", err)
	}
	page := normalizePage(filter.PageRequest)
	query := `SELECT sys_user_id, login_username, realname, telphone, sex,
	                 avatar_url, user_no, is_admin, state, sys_type, belong_info_id,
	                 created_at, updated_at
	          FROM t_sys_user WHERE ` + where + ` ORDER BY created_at DESC`
	queryArgs := append([]interface{}{}, args...)
	if page.PageSize > 0 {
		query += " LIMIT ? OFFSET ?"
		queryArgs = append(queryArgs, page.PageSize, (page.PageNumber-1)*page.PageSize)
	}
	rows, err := r.db.QueryContext(ctx, query, queryArgs...)
	if err != nil {
		return management.Page[auth.User]{}, fmt.Errorf("查询用户列表：%w", err)
	}
	defer rows.Close()

	records := make([]auth.User, 0)
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return management.Page[auth.User]{}, err
		}
		records = append(records, user)
	}
	if err := rows.Err(); err != nil {
		return management.Page[auth.User]{}, err
	}
	return buildPage(records, total, page), nil
}

func (r *MySQLRepository) GetUser(ctx context.Context, userID int64, sysType, belongInfoID string) (auth.User, error) {
	query := `SELECT sys_user_id, login_username, realname, telphone, sex,
	                 avatar_url, user_no, is_admin, state, sys_type, belong_info_id,
	                 created_at, updated_at
	          FROM t_sys_user
	          WHERE sys_user_id = ? AND sys_type = ? AND belong_info_id = ?
	          LIMIT 1`
	user, err := scanUser(r.db.QueryRowContext(ctx, query, userID, sysType, belongInfoID))
	if errors.Is(err, sql.ErrNoRows) {
		return auth.User{}, auth.ErrNotFound
	}
	return user, err
}

func (r *MySQLRepository) CreateUser(ctx context.Context, user auth.User, passwordHash, salt string) (int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("开启用户创建事务：%w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx,
		`INSERT INTO t_sys_user
		 (login_username, realname, telphone, sex, avatar_url, user_no, is_admin, state, sys_type, belong_info_id)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		user.LoginUsername, user.Realname, user.Telphone, user.Sex, user.AvatarURL,
		user.UserNo, user.IsAdmin, user.State, user.SysType, user.BelongInfoID,
	)
	if err != nil {
		if isDuplicateKey(err) {
			return 0, managementBusinessError("登录用户名、手机号或员工编号已存在！")
		}
		return 0, fmt.Errorf("新增 t_sys_user：%w", err)
	}
	userID, err := result.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("读取新用户 ID：%w", err)
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO t_sys_user_auth
		 (user_id, identity_type, identifier, credential, salt, sys_type)
		 VALUES (?, 1, ?, ?, ?, ?), (?, 2, ?, ?, ?, ?)`,
		userID, user.LoginUsername, passwordHash, salt, user.SysType,
		userID, user.Telphone, passwordHash, salt, user.SysType,
	)
	if err != nil {
		if isDuplicateKey(err) {
			return 0, managementBusinessError("登录用户名或手机号已存在！")
		}
		return 0, fmt.Errorf("新增 t_sys_user_auth：%w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("提交用户创建事务：%w", err)
	}
	return userID, nil
}

func (r *MySQLRepository) UpdateUser(ctx context.Context, userID int64, sysType, belongInfoID string, update management.UserUpdate, passwordHash string) error {
	sets := make([]string, 0, 8)
	args := make([]interface{}, 0, 12)
	if update.LoginUsername != nil {
		sets = append(sets, "login_username = ?")
		args = append(args, strings.TrimSpace(*update.LoginUsername))
	}
	if update.Realname != nil {
		sets = append(sets, "realname = ?")
		args = append(args, strings.TrimSpace(*update.Realname))
	}
	if update.Telphone != nil {
		sets = append(sets, "telphone = ?")
		args = append(args, strings.TrimSpace(*update.Telphone))
	}
	if update.AvatarURL != nil {
		sets = append(sets, "avatar_url = ?")
		args = append(args, *update.AvatarURL)
	}
	if update.Sex != nil {
		sets = append(sets, "sex = ?")
		args = append(args, *update.Sex)
	}
	if update.UserNo != nil {
		sets = append(sets, "user_no = ?")
		args = append(args, strings.TrimSpace(*update.UserNo))
	}
	if update.IsAdmin != nil {
		sets = append(sets, "is_admin = ?")
		args = append(args, *update.IsAdmin)
	}
	if update.State != nil {
		sets = append(sets, "state = ?")
		args = append(args, *update.State)
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开启用户修改事务：%w", err)
	}
	defer tx.Rollback()

	var exists int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM t_sys_user
		 WHERE sys_user_id = ? AND sys_type = ? AND belong_info_id = ?`,
		userID, sysType, belongInfoID,
	).Scan(&exists); err != nil {
		return fmt.Errorf("检查待修改用户：%w", err)
	}
	if exists == 0 {
		return auth.ErrNotFound
	}
	if len(sets) > 0 {
		args = append(args, userID, sysType, belongInfoID)
		_, err = tx.ExecContext(ctx,
			"UPDATE t_sys_user SET "+strings.Join(sets, ", ")+" WHERE sys_user_id = ? AND sys_type = ? AND belong_info_id = ?",
			args...,
		)
		if err != nil {
			if isDuplicateKey(err) {
				return managementBusinessError("登录用户名、手机号或员工编号已关联其他用户！")
			}
			return fmt.Errorf("更新 t_sys_user：%w", err)
		}
	}

	if passwordHash != "" {
		_, err = tx.ExecContext(ctx,
			`UPDATE t_sys_user_auth
			 SET credential = ?
			 WHERE user_id = ? AND sys_type = ? AND salt <> ''`,
			passwordHash, userID, sysType,
		)
		if err != nil {
			return fmt.Errorf("重置用户登录凭证：%w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("提交用户修改事务：%w", err)
	}
	return nil
}

func (r *MySQLRepository) DeleteUser(ctx context.Context, userID int64, sysType, belongInfoID string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开启用户删除事务：%w", err)
	}
	defer tx.Rollback()

	var exists int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM t_sys_user
		 WHERE sys_user_id = ? AND sys_type = ? AND belong_info_id = ?`,
		userID, sysType, belongInfoID,
	).Scan(&exists); err != nil {
		return fmt.Errorf("检查待删除用户：%w", err)
	}
	if exists == 0 {
		return auth.ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM t_sys_user_auth WHERE user_id = ? AND sys_type = ?`, userID, sysType); err != nil {
		return fmt.Errorf("删除用户认证信息：%w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM t_sys_user_role_rela WHERE user_id = ?`, userID); err != nil {
		return fmt.Errorf("删除用户角色关联：%w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM t_sys_user
		 WHERE sys_user_id = ? AND sys_type = ? AND belong_info_id = ?`,
		userID, sysType, belongInfoID,
	); err != nil {
		return fmt.Errorf("删除用户：%w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("提交用户删除事务：%w", err)
	}
	return nil
}

func (r *MySQLRepository) IsDefaultMerchantAdmin(ctx context.Context, userID int64, belongInfoID string) (bool, error) {
	var count int
	err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM t_sys_user
		 WHERE sys_user_id = ? AND sys_type = 'MCH' AND belong_info_id = ? AND is_admin = 1`,
		userID, belongInfoID,
	).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("检查商户默认管理员：%w", err)
	}
	return count > 0, nil
}

func (r *MySQLRepository) ListManagedRoles(ctx context.Context, sysType, belongInfoID string, filter management.RoleFilter) (management.Page[management.Role], error) {
	conditions := []string{"sys_type = ?", "belong_info_id = ?"}
	args := []interface{}{sysType, belongInfoID}
	if strings.TrimSpace(filter.RoleID) != "" {
		conditions = append(conditions, "role_id LIKE ?")
		args = append(args, "%"+strings.TrimSpace(filter.RoleID)+"%")
	}
	if strings.TrimSpace(filter.RoleName) != "" {
		conditions = append(conditions, "role_name LIKE ?")
		args = append(args, "%"+strings.TrimSpace(filter.RoleName)+"%")
	}
	where := strings.Join(conditions, " AND ")
	var total int64
	if err := r.db.QueryRowContext(ctx, "SELECT COUNT(1) FROM t_sys_role WHERE "+where, args...).Scan(&total); err != nil {
		return management.Page[management.Role]{}, fmt.Errorf("统计角色列表：%w", err)
	}
	page := normalizePage(filter.PageRequest)
	query := `SELECT role_id, role_name, sys_type, belong_info_id, updated_at
	          FROM t_sys_role WHERE ` + where + ` ORDER BY updated_at DESC`
	queryArgs := append([]interface{}{}, args...)
	if page.PageSize > 0 {
		query += " LIMIT ? OFFSET ?"
		queryArgs = append(queryArgs, page.PageSize, (page.PageNumber-1)*page.PageSize)
	}
	rows, err := r.db.QueryContext(ctx, query, queryArgs...)
	if err != nil {
		return management.Page[management.Role]{}, fmt.Errorf("查询角色列表：%w", err)
	}
	defer rows.Close()
	records := make([]management.Role, 0)
	for rows.Next() {
		var role management.Role
		var updatedAt time.Time
		if err := rows.Scan(&role.RoleID, &role.RoleName, &role.SysType, &role.BelongInfoID, &updatedAt); err != nil {
			return management.Page[management.Role]{}, fmt.Errorf("读取角色列表：%w", err)
		}
		role.UpdatedAt = updatedAt.UnixMilli()
		records = append(records, role)
	}
	if err := rows.Err(); err != nil {
		return management.Page[management.Role]{}, err
	}
	return buildPage(records, total, page), nil
}

func (r *MySQLRepository) GetRole(ctx context.Context, roleID, sysType, belongInfoID string) (management.Role, error) {
	var role management.Role
	var updatedAt time.Time
	err := r.db.QueryRowContext(ctx,
		`SELECT role_id, role_name, sys_type, belong_info_id, updated_at
		 FROM t_sys_role
		 WHERE role_id = ? AND sys_type = ? AND belong_info_id = ?
		 LIMIT 1`,
		roleID, sysType, belongInfoID,
	).Scan(&role.RoleID, &role.RoleName, &role.SysType, &role.BelongInfoID, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return management.Role{}, auth.ErrNotFound
	}
	if err != nil {
		return management.Role{}, fmt.Errorf("查询角色详情：%w", err)
	}
	role.UpdatedAt = updatedAt.UnixMilli()
	return role, nil
}

func (r *MySQLRepository) CreateRole(ctx context.Context, role management.Role, entIDs []string, setEntitlements bool) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开启角色创建事务：%w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO t_sys_role (role_id, role_name, sys_type, belong_info_id)
		 VALUES (?, ?, ?, ?)`,
		role.RoleID, role.RoleName, role.SysType, role.BelongInfoID,
	); err != nil {
		if isDuplicateKey(err) {
			return managementBusinessError("角色ID已存在！")
		}
		return fmt.Errorf("新增角色：%w", err)
	}
	if setEntitlements {
		if err := validateEntitlements(ctx, tx, role.SysType, entIDs); err != nil {
			return err
		}
		if err := replaceRoleEntitlements(ctx, tx, role.RoleID, entIDs); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("提交角色创建事务：%w", err)
	}
	return nil
}

func (r *MySQLRepository) UpdateRole(ctx context.Context, roleID, sysType, belongInfoID string, update management.RoleWriteRequest, entIDs []string, setEntitlements bool) ([]int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("开启角色修改事务：%w", err)
	}
	defer tx.Rollback()

	var exists int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM t_sys_role
		 WHERE role_id = ? AND sys_type = ? AND belong_info_id = ?`,
		roleID, sysType, belongInfoID,
	).Scan(&exists); err != nil {
		return nil, fmt.Errorf("检查待修改角色：%w", err)
	}
	if exists == 0 {
		return nil, auth.ErrNotFound
	}
	if strings.TrimSpace(update.RoleName) != "" {
		if _, err := tx.ExecContext(ctx,
			`UPDATE t_sys_role SET role_name = ?
			 WHERE role_id = ? AND sys_type = ? AND belong_info_id = ?`,
			strings.TrimSpace(update.RoleName), roleID, sysType, belongInfoID,
		); err != nil {
			return nil, fmt.Errorf("更新角色名称：%w", err)
		}
	}
	var affectedUsers []int64
	if setEntitlements {
		if err := validateEntitlements(ctx, tx, sysType, entIDs); err != nil {
			return nil, err
		}
		if err := replaceRoleEntitlements(ctx, tx, roleID, entIDs); err != nil {
			return nil, err
		}
		affectedUsers, err = listUsersForRole(ctx, tx, roleID, sysType, belongInfoID)
		if err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("提交角色修改事务：%w", err)
	}
	return affectedUsers, nil
}

func (r *MySQLRepository) DeleteRole(ctx context.Context, roleID, sysType, belongInfoID string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开启角色删除事务：%w", err)
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM t_sys_role
		 WHERE role_id = ? AND sys_type = ? AND belong_info_id = ?`,
		roleID, sysType, belongInfoID,
	).Scan(&exists); err != nil {
		return fmt.Errorf("检查待删除角色：%w", err)
	}
	if exists == 0 {
		return auth.ErrNotFound
	}
	var assigned int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM t_sys_user_role_rela WHERE role_id = ?`,
		roleID,
	).Scan(&assigned); err != nil {
		return fmt.Errorf("检查角色用户关联：%w", err)
	}
	if assigned > 0 {
		return managementBusinessError("当前角色已分配到用户, 不可删除！")
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM t_sys_role_ent_rela WHERE role_id = ?`, roleID); err != nil {
		return fmt.Errorf("删除角色权限关联：%w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM t_sys_role WHERE role_id = ? AND sys_type = ? AND belong_info_id = ?`,
		roleID, sysType, belongInfoID,
	); err != nil {
		return fmt.Errorf("删除角色：%w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("提交角色删除事务：%w", err)
	}
	return nil
}

func isDuplicateKey(err error) bool {
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}

func managementBusinessError(message string) error {
	return &management.BusinessError{Message: message}
}
