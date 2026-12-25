-- +goose Up
-- uk_open_user 保证每个用户最多有一个未关闭的工单；last_message_at 是最后一条消息的时间，关闭时不变；
-- unread 表示有用户还没有打开看过的客服回复；waiting_since 是用户开始等待客服回复的时间，没有在等待时为 NULL
CREATE TABLE ticket (
    id              BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id         BIGINT       NOT NULL,
    subject         VARCHAR(120) NOT NULL,
    level           VARCHAR(8)   CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    status          VARCHAR(8)   CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT 'open',
    reply_status    VARCHAR(8)   CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT 'waiting',
    unread          BOOLEAN      NOT NULL DEFAULT FALSE,
    created_at      DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_message_at DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    waiting_since   DATETIME     NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_open_user ((IF(status = 'open', user_id, NULL))),
    KEY idx_user (user_id, id),
    KEY idx_status (status, reply_status, last_message_at),
    KEY idx_last_message (last_message_at, id),
    CONSTRAINT fk_ticket_user FOREIGN KEY (user_id) REFERENCES user (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE ticket;
