-- +goose Up
-- public_body 是去掉受限段落后的正文，没有有效订阅的用户只能搜索到它
CREATE TABLE knowledge (
    id          BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    language    VARCHAR(8)   NOT NULL,
    category    VARCHAR(64)  NOT NULL,
    title       VARCHAR(120) NOT NULL,
    body        MEDIUMTEXT   NOT NULL,
    public_body MEDIUMTEXT   NOT NULL,
    visible     BOOLEAN      NOT NULL DEFAULT TRUE,
    sort        INT          NOT NULL DEFAULT 0,
    created_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE knowledge;
