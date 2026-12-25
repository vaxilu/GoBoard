-- +goose Up
-- 一次性登录令牌，只保存哈希，使用后删除
CREATE TABLE login_token (
    token_hash BINARY(32) NOT NULL PRIMARY KEY,
    user_id    BIGINT     NOT NULL,
    expires_at DATETIME   NOT NULL,
    KEY idx_expires (expires_at),
    CONSTRAINT fk_login_token_user FOREIGN KEY (user_id) REFERENCES user (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE login_token;
