-- +goose Up
-- audience 是会话所属的一端：user 或 admin；ip 是最近一次活动的地址
CREATE TABLE session (
    id           BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id      BIGINT       NOT NULL,
    audience     VARCHAR(8)   CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    user_agent   VARCHAR(255) NOT NULL,
    ip           VARCHAR(45)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    created_at   DATETIME     NOT NULL,
    last_seen_at DATETIME     NOT NULL,
    expires_at   DATETIME     NOT NULL,
    KEY idx_user (user_id, audience, last_seen_at),
    KEY idx_expires (expires_at),
    CONSTRAINT fk_session_user FOREIGN KEY (user_id) REFERENCES user (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE session;
