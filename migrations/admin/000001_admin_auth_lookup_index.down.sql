-- 回滚仅删除本次新增的查询索引，不触碰原版业务数据。
ALTER TABLE t_sys_user_auth
    DROP INDEX idx_t_sys_user_auth_login;
