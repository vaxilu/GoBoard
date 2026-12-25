-- +goose Up
-- 对用户的批量操作及其进度。request_id 由页面生成，重复提交时不再执行，request_hash 是操作人和请求内容的 SHA-256；
-- processed 是已处理的数量，changed 是实际修改的数量，其余为跳过；status 为 running、stopped、revoked、done。
-- operator_version 是提交时操作者的 user.token_version，改密码后不再继续执行，为 NULL 时不核对
CREATE TABLE user_batch (
    id               BIGINT      NOT NULL AUTO_INCREMENT PRIMARY KEY,
    request_id       VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    request_hash     CHAR(64)    CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    operator_id      BIGINT      NOT NULL,
    operator_version INT         NULL,
    action           VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    params           JSON        NOT NULL,
    status           VARCHAR(16) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT 'running',
    total            INT         NOT NULL,
    processed        INT         NOT NULL DEFAULT 0,
    changed          INT         NOT NULL DEFAULT 0,
    created_at       DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at       DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_request (request_id),
    KEY idx_updated (updated_at)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE user_batch;
