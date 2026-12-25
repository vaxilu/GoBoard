-- +goose Up
-- type：amount 减免固定金额，value 为分；percent 减免原价的百分比，value 为 1 到 100。
-- plan_ids、periods 为空数组时不限定；max_uses、max_per_user、starts_at、ends_at 为 NULL 时不限。
-- used_count 在下单时增加，订单取消时减少。batch_id 是 coupon_batch 的 ID，单独新建的为 NULL。
CREATE TABLE coupon (
    id           BIGINT      NOT NULL AUTO_INCREMENT PRIMARY KEY,
    code         VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    name         VARCHAR(64) NOT NULL,
    type         VARCHAR(16) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    value        BIGINT      NOT NULL,
    enabled      BOOLEAN     NOT NULL,
    max_uses     INT         NULL,
    max_per_user INT         NULL,
    used_count   INT         NOT NULL DEFAULT 0,
    plan_ids     JSON        NOT NULL,
    periods      JSON        NOT NULL,
    starts_at    DATETIME    NULL,
    ends_at      DATETIME    NULL,
    batch_id     BIGINT      NULL,
    created_at   DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at   DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_code (code),
    KEY idx_batch (batch_id),
    CONSTRAINT ck_coupon_value CHECK (value > 0 AND (type <> 'percent' OR value <= 100)),
    CONSTRAINT ck_coupon_used CHECK (used_count >= 0)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE coupon;
