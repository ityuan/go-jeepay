## -- ++++ [v3.0.0] ===> [v3.1.0]  ====

-- 增加转账渠道响应数据字段
alter table t_transfer_order add column `channel_res_data` TEXT DEFAULT NULL COMMENT '渠道响应数据（如微信确认数据包）' after `channel_order_no`;

