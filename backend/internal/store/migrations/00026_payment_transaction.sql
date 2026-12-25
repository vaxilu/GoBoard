-- +goose Up
-- 每笔到账一行，payment_id、gateway 为 NULL 表示由管理员标记收款，gateway 是支付平台的代码。
-- 唯一约束保证同一流水只入账一次。多个支付方式可能属于同一个商户，因此同一订单的流水按平台去重，而不是按支付方式。
-- usage_type：order 用于订单，balance 全部存入用户余额，unclaimed 用户已删除、需人工处理。
-- credited 是其中存入余额的金额，用于订单时为多付的部分。
-- 按日统计收款与用户消费排行只读 idx_created
CREATE TABLE payment_transaction (
    id             BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    order_id       BIGINT       NOT NULL,
    payment_id     BIGINT       NULL,
    gateway        VARCHAR(32)  CHARACTER SET ascii COLLATE ascii_bin NULL,
    transaction_no VARCHAR(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    amount         BIGINT       NOT NULL,
    credited       BIGINT       NOT NULL,
    usage_type     VARCHAR(16)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    created_at     DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_order_transaction (order_id, gateway, transaction_no),
    KEY idx_created (created_at, order_id, amount),
    KEY idx_transaction_no (transaction_no),
    CONSTRAINT fk_transaction_order FOREIGN KEY (order_id) REFERENCES orders (id),
    CONSTRAINT ck_transaction_amount CHECK (amount > 0 AND credited BETWEEN 0 AND amount)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE payment_transaction;
