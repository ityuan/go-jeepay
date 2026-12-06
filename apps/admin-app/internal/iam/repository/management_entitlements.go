package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ityuan/go-jeepay/apps/admin-app/internal/iam/auth"
	"github.com/ityuan/go-jeepay/apps/admin-app/internal/iam/management"
)

func (r *MySQLRepository) ListEntitlements(ctx context.Context, sysType string) ([]auth.Menu, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT ent_id, ent_name, menu_icon, menu_uri, component_name,
		        ent_type, quick_jump, state, pid, ent_sort, sys_type,
		        created_at, updated_at
		 FROM t_sys_entitlement
		 WHERE sys_type = ?
		 ORDER BY ent_sort ASC, ent_id ASC`,
		sysType,
	)
	if err != nil {
		return nil, fmt.Errorf("查询权限菜单：%w", err)
	}
	defer rows.Close()
	records := make([]auth.Menu, 0)
	for rows.Next() {
		item, err := scanEntitlement(rows)
		if err != nil {
			return nil, err
		}
		records = append(records, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return records, nil
}

func (r *MySQLRepository) GetEntitlement(ctx context.Context, entID, sysType string) (auth.Menu, error) {
	item, err := scanEntitlement(r.db.QueryRowContext(ctx,
		`SELECT ent_id, ent_name, menu_icon, menu_uri, component_name,
		        ent_type, quick_jump, state, pid, ent_sort, sys_type,
		        created_at, updated_at
		 FROM t_sys_entitlement WHERE ent_id = ? AND sys_type = ? LIMIT 1`,
		entID, sysType,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return auth.Menu{}, auth.ErrNotFound
	}
	return item, err
}

func (r *MySQLRepository) UpdateEntitlement(ctx context.Context, entID, sysType string, update management.EntitlementUpdateRequest) error {
	sets := make([]string, 0, 5)
	args := make([]interface{}, 0, 7)
	if update.EntName != nil {
		sets = append(sets, "ent_name = ?")
		args = append(args, strings.TrimSpace(*update.EntName))
	}
	if update.MenuURI != nil {
		sets = append(sets, "menu_uri = ?")
		args = append(args, *update.MenuURI)
	}
	if update.EntSort != nil {
		sets = append(sets, "ent_sort = ?")
		args = append(args, *update.EntSort)
	}
	if update.QuickJump != nil {
		sets = append(sets, "quick_jump = ?")
		args = append(args, *update.QuickJump)
	}
	if update.State != nil {
		sets = append(sets, "state = ?")
		args = append(args, *update.State)
	}
	if len(sets) == 0 {
		return nil
	}
	args = append(args, entID, sysType)
	result, err := r.db.ExecContext(ctx,
		"UPDATE t_sys_entitlement SET "+strings.Join(sets, ", ")+" WHERE ent_id = ? AND sys_type = ?",
		args...,
	)
	if err != nil {
		return fmt.Errorf("更新菜单权限：%w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		_, err := r.GetEntitlement(ctx, entID, sysType)
		if errors.Is(err, auth.ErrNotFound) {
			return auth.ErrNotFound
		}
		return err
	}
	return nil
}

func scanEntitlement(row rowScanner) (auth.Menu, error) {
	var item auth.Menu
	var menuIcon, menuURI, componentName sql.NullString
	var createdAt, updatedAt time.Time
	err := row.Scan(
		&item.EntID, &item.EntName, &menuIcon, &menuURI, &componentName,
		&item.EntType, &item.QuickJump, &item.State, &item.PID, &item.EntSort,
		&item.SysType, &createdAt, &updatedAt,
	)
	if err != nil {
		return auth.Menu{}, err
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
	return item, nil
}
