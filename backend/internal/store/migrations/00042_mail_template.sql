-- +goose Up
-- 管理员自定义的邮件模板，没有记录的使用内置内容
CREATE TABLE mail_template (
    name       VARCHAR(32)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL PRIMARY KEY,
    subject    VARCHAR(255) NOT NULL,
    content    MEDIUMTEXT   NOT NULL,
    updated_at DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE mail_template;
