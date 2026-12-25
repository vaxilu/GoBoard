-- +goose Up
-- updated_at 只在标题、内容或图片变化时更新，用户端据此判断弹窗公告是否需要再次弹出
CREATE TABLE notice (
    id         BIGINT        NOT NULL AUTO_INCREMENT PRIMARY KEY,
    title      VARCHAR(120)  NOT NULL,
    content    MEDIUMTEXT    NOT NULL,
    image_url  VARCHAR(2048) NOT NULL DEFAULT '',
    tags       JSON          NOT NULL,
    popup      BOOLEAN       NOT NULL DEFAULT FALSE,
    visible    BOOLEAN       NOT NULL DEFAULT TRUE,
    sort       INT           NOT NULL DEFAULT 0,
    created_at DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE notice;
