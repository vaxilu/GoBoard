-- +goose Up
-- 邮箱验证码，使用后删除。seed 是随机数，验证码由它和程序密钥算出；attempts 是已经尝试的次数
CREATE TABLE email_code (
    purpose    VARCHAR(16)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    email      VARCHAR(254) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    seed       BINARY(32)   NOT NULL,
    attempts   INT          NOT NULL DEFAULT 0,
    expires_at DATETIME     NOT NULL,
    PRIMARY KEY (purpose, email),
    KEY idx_expires (expires_at)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE email_code;
