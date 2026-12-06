package repository

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/ityuan/go-jeepay/apps/admin-app/internal/iam/auth"
)

func (r *MySQLRepository) FindPasswordCredential(ctx context.Context, userID int64, sysType string) (string, error) {
	var credential string
	err := r.db.QueryRowContext(ctx,
		`SELECT credential
		 FROM t_sys_user_auth
		 WHERE user_id = ? AND identity_type = 1 AND sys_type = ?
		 LIMIT 1`,
		userID, sysType,
	).Scan(&credential)
	if err == sql.ErrNoRows {
		return "", auth.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("查询用户密码凭证：%w", err)
	}
	return credential, nil
}

func (r *MySQLRepository) UpdatePasswordCredential(ctx context.Context, userID int64, sysType, credential string) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE t_sys_user_auth
		 SET credential = ?
		 WHERE user_id = ? AND sys_type = ? AND salt <> ''`,
		credential, userID, sysType,
	)
	if err != nil {
		return fmt.Errorf("更新用户密码凭证：%w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return auth.ErrNotFound
	}
	return nil
}
