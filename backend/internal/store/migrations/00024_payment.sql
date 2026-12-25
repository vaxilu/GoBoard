-- +goose Up
-- token 是回调地址中的随机串。fee_rate 的单位为 0.01%。
-- exchange_rate 是 1 单位站点货币折合的支付平台货币，两者相同时为空。
CREATE TABLE payment (
    id             BIGINT        NOT NULL AUTO_INCREMENT PRIMARY KEY,
    token          VARCHAR(32)   CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    gateway        VARCHAR(32)   CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    name           VARCHAR(64)   NOT NULL,
    icon_url       VARCHAR(2048) NOT NULL DEFAULT '',
    gateway_config JSON          NOT NULL,
    notify_origin  VARCHAR(255)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
    fee_fixed      BIGINT        NOT NULL DEFAULT 0,
    fee_rate       INT           NOT NULL DEFAULT 0,
    exchange_rate  VARCHAR(24)   CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
    enabled        BOOLEAN       NOT NULL DEFAULT FALSE,
    sort           INT           NOT NULL DEFAULT 0,
    created_at     DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at     DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    UNIQUE KEY uk_token (token),
    CONSTRAINT ck_payment_fee CHECK (fee_fixed >= 0 AND fee_rate BETWEEN 0 AND 10000)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE payment;
