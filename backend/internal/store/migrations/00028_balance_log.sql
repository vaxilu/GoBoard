-- +goose Up
-- 余额与佣金余额的每次变动，金额单位为分。account：balance 余额、commission 佣金余额；
-- balance_after 是变动后的金额；ref 是关联的订单号等；operator_id 是执行操作的管理员，其他来源为 NULL
CREATE TABLE balance_log (
    id            BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id       BIGINT       NOT NULL,
    account       VARCHAR(16)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    kind          VARCHAR(16)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    amount        BIGINT       NOT NULL,
    balance_after BIGINT       NOT NULL,
    ref           VARCHAR(64)  NOT NULL DEFAULT '',
    operator_id   BIGINT       NULL,
    note          VARCHAR(255) NOT NULL DEFAULT '',
    created_at    DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    KEY idx_user (user_id, id),
    CONSTRAINT fk_balance_log_user FOREIGN KEY (user_id) REFERENCES user (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE balance_log;
