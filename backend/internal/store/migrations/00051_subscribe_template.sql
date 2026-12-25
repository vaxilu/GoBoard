-- +goose Up
-- 管理员自定义的订阅模板，没有记录的使用内置内容
CREATE TABLE subscribe_template (
    name       VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL PRIMARY KEY,
    content    MEDIUMTEXT  NOT NULL,
    updated_at DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE subscribe_template;
