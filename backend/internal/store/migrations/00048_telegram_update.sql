-- +goose Up
-- 已处理的 update，用于识别重复投递。update_id 由每个机器人各自编号
CREATE TABLE telegram_update (
    bot_id     BIGINT   NOT NULL,
    update_id  BIGINT   NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (bot_id, update_id),
    KEY idx_created (created_at)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE telegram_update;
