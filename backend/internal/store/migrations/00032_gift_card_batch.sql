-- +goose Up
-- 一次生成的兑换码。request_id 由页面生成，重复提交时返回已有的批次
CREATE TABLE gift_card_batch (
    id           BIGINT      NOT NULL AUTO_INCREMENT PRIMARY KEY,
    template_id  BIGINT      NOT NULL,
    request_id   VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    request_hash CHAR(64)    CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    created_at   DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_request (request_id),
    KEY idx_template (template_id),
    CONSTRAINT fk_gift_batch_template FOREIGN KEY (template_id) REFERENCES gift_card_template (id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE gift_card_batch;
