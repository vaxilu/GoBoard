-- +goose Up
-- 群发的进度：content 是群发的内容和收件人范围，结束后清空；after_id 之前的用户已经安排发送，
-- max_id 是提交时最新的用户；status 为 sending、paused、stopped、done。
-- request_id、request_hash 的含义与 user_batch 的同名列相同
CREATE TABLE mail_broadcast (
    id           BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    subject      VARCHAR(200) NOT NULL,
    content      JSON         NOT NULL,
    status       VARCHAR(16)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT 'sending',
    after_id     BIGINT       NOT NULL DEFAULT 0,
    max_id       BIGINT       NOT NULL,
    total        BIGINT       NOT NULL,
    processed    BIGINT       NOT NULL DEFAULT 0,
    created_at   DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at   DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    request_id   VARCHAR(64)  CHARACTER SET ascii COLLATE ascii_bin NULL,
    request_hash CHAR(64)     CHARACTER SET ascii COLLATE ascii_bin NULL,
    UNIQUE KEY uk_request (request_id),
    KEY idx_updated (updated_at)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE mail_broadcast;
