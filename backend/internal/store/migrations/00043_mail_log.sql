-- +goose Up
-- 每次尝试发送记录一行，error 为空表示成功；subject 中的验证码已遮盖
CREATE TABLE mail_log (
    id         BIGINT        NOT NULL AUTO_INCREMENT PRIMARY KEY,
    email      VARCHAR(254)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    template   VARCHAR(32)   CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    subject    VARCHAR(255)  NOT NULL,
    error      VARCHAR(1000) NOT NULL,
    created_at DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP,
    KEY idx_created (created_at)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE mail_log;
