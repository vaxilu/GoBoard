-- +goose Up
-- 每笔订单给每一级上级发放的佣金，level 从 1 开始，1 是直接邀请人。唯一约束保证每级只发放一次。
-- user_id 是得到佣金的用户，删除后为 NULL。按日统计佣金只读 idx_created
CREATE TABLE commission_log (
    id         BIGINT   NOT NULL AUTO_INCREMENT PRIMARY KEY,
    order_id   BIGINT   NOT NULL,
    level      TINYINT  NOT NULL,
    user_id    BIGINT   NULL,
    amount     BIGINT   NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_order_level (order_id, level),
    KEY idx_user (user_id, id),
    KEY idx_created (created_at, amount),
    CONSTRAINT fk_commission_log_order FOREIGN KEY (order_id) REFERENCES orders (id),
    CONSTRAINT fk_commission_log_user FOREIGN KEY (user_id) REFERENCES user (id) ON DELETE SET NULL,
    CONSTRAINT ck_commission_log CHECK (amount > 0 AND level BETWEEN 1 AND 3)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE commission_log;
