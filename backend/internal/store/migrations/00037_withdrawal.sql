-- +goose Up
-- 佣金提现，申请时已从佣金余额扣除。status：pending 待审核、approved 已通过、rejected 已驳回并退回佣金余额。
-- user_email 是申请时的邮箱；language 是用户的语言，用于回复工单；operator_id 是审核的管理员
CREATE TABLE withdrawal (
    id          BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id     BIGINT       NULL,
    user_email  VARCHAR(254) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    amount      BIGINT       NOT NULL,
    method      VARCHAR(64)  NOT NULL,
    account     VARCHAR(255) NOT NULL,
    status      VARCHAR(16)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT 'pending',
    note        VARCHAR(255) NOT NULL DEFAULT '',
    ticket_id   BIGINT       NOT NULL,
    language    VARCHAR(8)   CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    operator_id BIGINT       NULL,
    created_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    reviewed_at DATETIME     NULL,
    KEY idx_user (user_id, id),
    KEY idx_status (status, id),
    CONSTRAINT fk_withdrawal_user FOREIGN KEY (user_id) REFERENCES user (id) ON DELETE SET NULL,
    CONSTRAINT ck_withdrawal_amount CHECK (amount > 0)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE withdrawal;
