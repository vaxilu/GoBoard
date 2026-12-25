-- +goose Up
-- used_at 不为空表示一次性邀请码已被使用；visits 是邀请链接的访问次数
CREATE TABLE invite_code (
    id         BIGINT      NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id    BIGINT      NOT NULL,
    code       VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    visits     BIGINT      NOT NULL DEFAULT 0,
    created_at DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    used_at    DATETIME    NULL,
    UNIQUE KEY uk_code (code),
    KEY idx_user (user_id),
    CONSTRAINT fk_invite_code_user FOREIGN KEY (user_id) REFERENCES user (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE invite_code;
