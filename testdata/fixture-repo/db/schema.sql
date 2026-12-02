-- 订单与发票主表。金额一律以「分」为单位存整数，避免浮点误差。
CREATE TABLE orders (
    id            VARCHAR(64) PRIMARY KEY,
    customer      VARCHAR(128) NOT NULL,
    amount_cents  BIGINT NOT NULL,
    status        VARCHAR(32) NOT NULL DEFAULT 'pending',
    created_at    TIMESTAMP NOT NULL DEFAULT now()
);

CREATE TABLE invoices (
    id            SERIAL PRIMARY KEY,
    order_id      VARCHAR(64) NOT NULL REFERENCES orders(id),
    customer      VARCHAR(128) NOT NULL,
    amount_cents  BIGINT NOT NULL,
    currency      VARCHAR(8) NOT NULL DEFAULT 'CNY',
    status        VARCHAR(32) NOT NULL DEFAULT 'draft',
    created_at    TIMESTAMP NOT NULL DEFAULT now()
);

CREATE INDEX idx_invoices_order ON invoices(order_id);
