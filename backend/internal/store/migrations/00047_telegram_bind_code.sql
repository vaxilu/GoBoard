-- +goose Up
-- 一次性绑定码，只保存哈希，使用后删除。每个用户只有最近生成的一个有效
CREATE TABLE telegram_bind_code (
    user_id    BIGINT     NOT NULL PRIMARY KEY,
    code_hash  BINARY(32) NOT NULL,
    expires_at DATETIME   NOT NULL,
    UNIQUE KEY uk_code (code_hash),
    KEY idx_expires (expires_at),
    CONSTRAINT fk_telegram_bind_code_user FOREIGN KEY (user_id) REFERENCES user (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE telegram_bind_code;
