-- +goose Up
-- 已设置 webhook 的机器人，最多一行；token 与系统设置中的不同时，表示它已停用但 webhook 尚未移除
CREATE TABLE telegram_bot (
    id            TINYINT      NOT NULL PRIMARY KEY,
    bot_id        BIGINT       NOT NULL,
    token         VARCHAR(255) NOT NULL,
    username      VARCHAR(64)  NOT NULL,
    -- secret 是已确认的 webhook 密钥，next_secret 是已提交但没有确认是否生效的密钥，没有时为空
    secret        VARCHAR(64)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    next_secret   VARCHAR(64)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    -- registered_at 是最近一次确认的时间
    registered_at DATETIME     NULL
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE telegram_bot;
