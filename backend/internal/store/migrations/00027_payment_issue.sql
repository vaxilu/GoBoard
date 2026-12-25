-- +goose Up
-- 需要管理员关注的支付问题，相同的问题只累加 occurrences，避免伪造的回调撑大数据表。
-- order_no、transaction_no 只在来源可信时填写，否则为空。
CREATE TABLE payment_issue (
    id          BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    payment_id  BIGINT       NOT NULL,
    kind        VARCHAR(16)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    order_no    VARCHAR(32)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
    transaction_no VARCHAR(255) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
    expected    VARCHAR(255) NOT NULL DEFAULT '',
    received    VARCHAR(255) NOT NULL DEFAULT '',
    ip          VARCHAR(45)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
    occurrences BIGINT       NOT NULL DEFAULT 1,
    created_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_at     DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_issue (payment_id, kind, order_no, transaction_no),
    KEY idx_last (last_at),
    CONSTRAINT fk_issue_payment FOREIGN KEY (payment_id) REFERENCES payment (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE payment_issue;
