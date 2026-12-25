-- +goose Up
-- 同一用户当天在同一节点多次触发同一规则只占一行，用 count 累计
CREATE TABLE audit_log (
    id        BIGINT   NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id   BIGINT   NOT NULL,
    server_id BIGINT   NOT NULL,
    rule_id   BIGINT   NOT NULL,
    date      DATE     NOT NULL,
    count     INT      NOT NULL DEFAULT 1,
    last_at   DATETIME NOT NULL,
    UNIQUE KEY uk_event (user_id, server_id, rule_id, date),
    KEY idx_last (last_at),
    CONSTRAINT fk_audit_user FOREIGN KEY (user_id) REFERENCES user (id) ON DELETE CASCADE,
    CONSTRAINT fk_audit_server FOREIGN KEY (server_id) REFERENCES server (id) ON DELETE CASCADE,
    CONSTRAINT fk_audit_rule FOREIGN KEY (rule_id) REFERENCES audit_rule (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE audit_log;
