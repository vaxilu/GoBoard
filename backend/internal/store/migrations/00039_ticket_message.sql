-- +goose Up
-- request_id 由管理端页面生成，重复提交时不再保存，request_hash 是操作人和请求内容的 SHA-256；其他来源的消息为 NULL
CREATE TABLE ticket_message (
    id           BIGINT      NOT NULL AUTO_INCREMENT PRIMARY KEY,
    ticket_id    BIGINT      NOT NULL,
    from_admin   BOOLEAN     NOT NULL,
    content      TEXT        NOT NULL,
    request_id   VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL,
    request_hash CHAR(64)    CHARACTER SET ascii COLLATE ascii_bin NULL,
    created_at   DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_request (request_id),
    KEY idx_ticket (ticket_id, id),
    CONSTRAINT fk_ticket_message_ticket FOREIGN KEY (ticket_id) REFERENCES ticket (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE ticket_message;
