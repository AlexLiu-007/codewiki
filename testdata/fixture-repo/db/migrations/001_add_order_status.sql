-- 增加订单状态字段，用于区分待支付/已支付/已取消。
-- 兼容性：默认值 pending，旧数据自动补齐，无需回填脚本。
ALTER TABLE orders ADD COLUMN status VARCHAR(32) NOT NULL DEFAULT 'pending';
