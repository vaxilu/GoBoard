-- +goose Up
-- 已通知管理员离线的节点，恢复后删除
CREATE TABLE telegram_offline_server (
    server_id  BIGINT   NOT NULL PRIMARY KEY,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT fk_telegram_offline_server FOREIGN KEY (server_id) REFERENCES server (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE telegram_offline_server;
