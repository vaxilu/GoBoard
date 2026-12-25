-- +goose Up
-- 不设外键：管理员删除后日志仍保留，邮箱为操作时的快照
CREATE TABLE admin_log (
    id           BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    admin_id     BIGINT       NOT NULL,
    admin_email  VARCHAR(254) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    ip           VARCHAR(45)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    method       VARCHAR(8)   CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    route        VARCHAR(128) NOT NULL,
    path         VARCHAR(512) NOT NULL,
    status       INT          NOT NULL,
    request_body TEXT         NOT NULL,
    created_at   DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    KEY idx_admin (admin_id, id),
    KEY idx_created (created_at)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE admin_log;
