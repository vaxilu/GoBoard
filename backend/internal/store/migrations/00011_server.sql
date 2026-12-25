-- +goose Up
-- node_id 是 soga 使用的节点 ID，子节点不单独对接，为 NULL。
-- traffic_limit 按实际流量计，traffic_reset_day 为每月重置日，两者为 NULL 表示不限、不自动重置
CREATE TABLE server (
    id                BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name              VARCHAR(64)  NOT NULL,
    protocol          VARCHAR(16)  NOT NULL,
    host              VARCHAR(253) NOT NULL,
    port              INT          NOT NULL,
    rate_percent      INT          NOT NULL DEFAULT 100,
    speed_limit       INT          NULL,
    sort              INT          NOT NULL DEFAULT 0,
    visible           BOOLEAN      NOT NULL DEFAULT TRUE,
    enabled           BOOLEAN      NOT NULL DEFAULT TRUE,
    api_key           CHAR(43)     CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    config            JSON         NOT NULL,
    client            JSON         NOT NULL,
    created_at        DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at        DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    node_id           INT          NULL,
    parent_id         BIGINT       NULL,
    tags              JSON         NOT NULL DEFAULT (JSON_ARRAY()),
    rate_ranges       JSON         NOT NULL DEFAULT (JSON_ARRAY()),
    upload            BIGINT       NOT NULL DEFAULT 0,
    download          BIGINT       NOT NULL DEFAULT 0,
    traffic_limit     BIGINT       NULL,
    stop_on_limit     BOOLEAN      NOT NULL DEFAULT FALSE,
    traffic_reset_day INT          NULL,
    traffic_reset_at  DATETIME     NULL,
    machine_id        BIGINT       NULL,
    config_token      VARCHAR(64)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
    UNIQUE KEY uk_name (name),
    UNIQUE KEY uk_node_id (node_id),
    KEY idx_config_token (config_token),
    CONSTRAINT fk_server_parent FOREIGN KEY (parent_id) REFERENCES server (id),
    CONSTRAINT fk_server_machine FOREIGN KEY (machine_id) REFERENCES machine (id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE server;
