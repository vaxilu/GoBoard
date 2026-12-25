-- +goose Up
-- upload、download 为重置前的用量；operator_id 是执行操作的管理员，自动重置时为 NULL
CREATE TABLE traffic_reset_log (
    id          BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id     BIGINT       NOT NULL,
    upload      BIGINT       NOT NULL,
    download    BIGINT       NOT NULL,
    source      VARCHAR(16)  NOT NULL,
    operator_id BIGINT       NULL,
    note        VARCHAR(255) NOT NULL DEFAULT '',
    created_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    KEY idx_user (user_id, id),
    KEY idx_created (created_at),
    CONSTRAINT fk_reset_log_user FOREIGN KEY (user_id) REFERENCES user (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE traffic_reset_log;
