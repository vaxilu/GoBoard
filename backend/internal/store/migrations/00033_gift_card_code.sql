-- +goose Up
-- expires_at 为 NULL 时不过期；用尽、过期由 used_count 和 expires_at 得出，不单独存储
CREATE TABLE gift_card_code (
    id          BIGINT      NOT NULL AUTO_INCREMENT PRIMARY KEY,
    code        VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    template_id BIGINT      NOT NULL,
    batch_id    BIGINT      NOT NULL,
    enabled     BOOLEAN     NOT NULL DEFAULT TRUE,
    max_uses    INT         NOT NULL,
    used_count  INT         NOT NULL DEFAULT 0,
    expires_at  DATETIME    NULL,
    created_at  DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_code (code),
    KEY idx_template (template_id),
    KEY idx_batch (batch_id),
    CONSTRAINT fk_gift_code_template FOREIGN KEY (template_id) REFERENCES gift_card_template (id),
    CONSTRAINT fk_gift_code_batch FOREIGN KEY (batch_id) REFERENCES gift_card_batch (id),
    CONSTRAINT ck_gift_code_used CHECK (used_count BETWEEN 0 AND max_uses)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE gift_card_code;
