-- 为原版登录认证查询增加联合索引，不改变任何历史业务字段或数据。
ALTER TABLE t_sys_user_auth
    ADD INDEX idx_t_sys_user_auth_login (identity_type, identifier, sys_type);
