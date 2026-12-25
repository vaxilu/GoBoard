-- +goose Up
-- 工单通知在 Telegram 中的消息，管理员回复它时据此找到工单。message_id 由每个机器人各自编号
CREATE TABLE telegram_ticket_message (
    bot_id     BIGINT   NOT NULL,
    chat_id    BIGINT   NOT NULL,
    message_id BIGINT   NOT NULL,
    ticket_id  BIGINT   NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (bot_id, chat_id, message_id),
    KEY idx_created (created_at),
    CONSTRAINT fk_telegram_ticket_message_ticket FOREIGN KEY (ticket_id) REFERENCES ticket (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE telegram_ticket_message;
