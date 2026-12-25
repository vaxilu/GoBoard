-- +goose Up
CREATE TABLE audit_rule_server (
    rule_id   BIGINT NOT NULL,
    server_id BIGINT NOT NULL,
    PRIMARY KEY (rule_id, server_id),
    CONSTRAINT fk_rule_server_rule FOREIGN KEY (rule_id) REFERENCES audit_rule (id) ON DELETE CASCADE,
    CONSTRAINT fk_rule_server_server FOREIGN KEY (server_id) REFERENCES server (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE audit_rule_server;
