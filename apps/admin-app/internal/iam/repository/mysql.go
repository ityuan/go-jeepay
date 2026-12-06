package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ityuan/go-jeepay/apps/admin-app/internal/iam/auth"
)

// MySQLRepository 只读写 admin-app 所拥有的用户、角色和菜单基础数据。
type MySQLRepository struct {
	db *sql.DB
}

func NewMySQLRepository(db *sql.DB) *MySQLRepository {
	return &MySQLRepository{db: db}
}

func (r *MySQLRepository) FindAuth(ctx context.Context, identifier string, identityType int8, sysType string) (auth.AuthRecord, error) {
	var record auth.AuthRecord
	err := r.db.QueryRowContext(ctx,
		`SELECT user_id, credential
		 FROM t_sys_user_auth
		 WHERE identity_type = ? AND identifier = ? AND sys_type = ?
		 LIMIT 1`,
		identityType, identifier, sysType,
	).Scan(&record.UserID, &record.Credential)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.AuthRecord{}, auth.ErrNotFound
	}
	if err != nil {
		return auth.AuthRecord{}, fmt.Errorf("查询 t_sys_user_auth：%w", err)
	}
	return record, nil
}

func (r *MySQLRepository) FindUser(ctx context.Context, userID int64, sysType string) (auth.User, error) {
	var user auth.User
	var avatarURL, userNo sql.NullString
	var createdAt, updatedAt time.Time
	err := r.db.QueryRowContext(ctx,
		`SELECT sys_user_id, login_username, realname, telphone, sex,
		        avatar_url, user_no, is_admin, state, sys_type, belong_info_id,
		        created_at, updated_at
		 FROM t_sys_user
		 WHERE sys_user_id = ? AND sys_type = ?
		 LIMIT 1`,
		userID, sysType,
	).Scan(
		&user.SysUserID, &user.LoginUsername, &user.Realname, &user.Telphone, &user.Sex,
		&avatarURL, &userNo, &user.IsAdmin, &user.State, &user.SysType, &user.BelongInfoID,
		&createdAt, &updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.User{}, auth.ErrNotFound
	}
	if err != nil {
		return auth.User{}, fmt.Errorf("查询 t_sys_user：%w", err)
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

func (r *MySQLRepository) HasLeftMenu(ctx context.Context, userID int64, sysType string) (bool, error) {
	var count int64
	err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(1)
		 FROM t_sys_entitlement
		 WHERE ent_id IN (
		     SELECT DISTINCT ent_id
		     FROM t_sys_role_ent_rela
		     WHERE role_id IN (
		         SELECT role_id FROM t_sys_user_role_rela WHERE user_id = ?
		     )
		 )
		   AND state = 1
		   AND ent_type = 'ML'
		   AND sys_type = ?`,
		userID, sysType,
	).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("检查用户左侧菜单权限：%w", err)
	}
	return count > 0, nil
}

func (r *MySQLRepository) FindMerchantState(ctx context.Context, merchantNo string) (int8, error) {
	var state int8
	err := r.db.QueryRowContext(ctx,
		`SELECT state FROM t_mch_info WHERE mch_no = ? LIMIT 1`,
		merchantNo,
	).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, auth.ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("查询 t_mch_info：%w", err)
	}
	return state, nil
}

func (r *MySQLRepository) ListRoles(ctx context.Context, userID int64) ([]string, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT role_id FROM t_sys_user_role_rela WHERE user_id = ? ORDER BY role_id`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("查询用户角色：%w", err)
	}
	defer rows.Close()

	result := make([]string, 0)
	for rows.Next() {
		var roleID string
		if err := rows.Scan(&roleID); err != nil {
			return nil, fmt.Errorf("读取用户角色：%w", err)
		}
		result = append(result, roleID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *MySQLRepository) ListEntitlementIDs(ctx context.Context, userID int64, isAdmin bool, sysType string) ([]string, error) {
	var query string
	var args []interface{}
	if isAdmin {
		query = `SELECT ent_id FROM t_sys_entitlement WHERE sys_type = ? AND state = 1 ORDER BY ent_id`
		args = []interface{}{sysType}
	} else {
		query = `SELECT DISTINCT ent_id
		         FROM t_sys_entitlement
		         WHERE ent_id IN (
		             SELECT DISTINCT re.ent_id
		             FROM t_sys_role_ent_rela re
		             LEFT JOIN t_sys_user_role_rela ur ON re.role_id = ur.role_id
		             WHERE ur.user_id = ?
		         )
		           AND sys_type = ?
		           AND state = 1
		         ORDER BY ent_id`
		args = []interface{}{userID, sysType}
	}
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("查询用户权限：%w", err)
	}
	defer rows.Close()

	result := make([]string, 0)
	for rows.Next() {
		var entitlementID string
		if err := rows.Scan(&entitlementID); err != nil {
			return nil, fmt.Errorf("读取用户权限：%w", err)
		}
		result = append(result, entitlementID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *MySQLRepository) ListMenus(ctx context.Context, entitlementIDs []string, sysType string) ([]auth.Menu, error) {
	if len(entitlementIDs) == 0 {
		return []auth.Menu{}, nil
	}
	placeholders := strings.TrimRight(strings.Repeat("?,", len(entitlementIDs)), ",")
	query := `SELECT ent_id, ent_name, menu_icon, menu_uri, component_name,
	                 ent_type, quick_jump, state, pid, ent_sort, sys_type,
	                 created_at, updated_at
	          FROM t_sys_entitlement
	          WHERE ent_id IN (` + placeholders + `)
	            AND ent_type IN ('ML', 'MO')
	            AND sys_type = ?
	            AND state = 1
	          ORDER BY ent_sort ASC`
	args := make([]interface{}, 0, len(entitlementIDs)+1)
	for _, entitlementID := range entitlementIDs {
		args = append(args, entitlementID)
	}
	args = append(args, sysType)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("查询用户菜单：%w", err)
	}
	defer rows.Close()

	result := make([]auth.Menu, 0)
	for rows.Next() {
		var item auth.Menu
		var menuIcon, menuURI, componentName sql.NullString
		var createdAt, updatedAt time.Time
		if err := rows.Scan(
			&item.EntID, &item.EntName, &menuIcon, &menuURI, &componentName,
			&item.EntType, &item.QuickJump, &item.State, &item.PID, &item.EntSort,
			&item.SysType, &createdAt, &updatedAt,
		); err != nil {
			return nil, fmt.Errorf("读取用户菜单：%w", err)
		}
		if menuIcon.Valid {
			item.MenuIcon = menuIcon.String
		}
		if menuURI.Valid {
			item.MenuURI = menuURI.String
		}
		if componentName.Valid {
			item.ComponentName = componentName.String
		}
		item.CreatedAt = createdAt.UnixMilli()
		item.UpdatedAt = updatedAt.UnixMilli()
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}
