-- +goose Up
-- 一次批量生成的优惠券。request_id 由页面生成，重复提交时返回同一批券码
CREATE TABLE coupon_batch (
    id           BIGINT      NOT NULL AUTO_INCREMENT PRIMARY KEY,
    request_id   VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    request_hash CHAR(64)    CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    created_at   DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_request (request_id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE coupon_batch;
