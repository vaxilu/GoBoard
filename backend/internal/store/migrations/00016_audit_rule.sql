-- +goose Up
-- all_servers 为 FALSE 时只作用于 audit_rule_server 中的节点；dns 只用于 dns 动作，outbound_id 只用于 proxy 动作
CREATE TABLE audit_rule (
    id          BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name        VARCHAR(64)  NOT NULL,
    created_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    action      VARCHAR(16)  NOT NULL DEFAULT 'block',
    matches     JSON         NOT NULL DEFAULT (JSON_ARRAY()),
    all_servers BOOLEAN      NOT NULL DEFAULT TRUE,
    dns         VARCHAR(512) NOT NULL DEFAULT '',
    outbound_id BIGINT       NULL,
    sort        INT          NOT NULL DEFAULT 0,
    CONSTRAINT fk_rule_outbound FOREIGN KEY (outbound_id) REFERENCES outbound (id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE audit_rule;
