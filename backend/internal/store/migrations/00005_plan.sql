-- +goose Up
CREATE TABLE plan (
    id            BIGINT      NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name          VARCHAR(64) NOT NULL,
    group_id      BIGINT      NOT NULL,
    traffic_limit BIGINT      NOT NULL,
    speed_limit   INT         NULL,
    device_limit  INT         NULL,
    reset_method  VARCHAR(32) NOT NULL,
    created_at    DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    prices        JSON        NOT NULL DEFAULT (JSON_OBJECT()),
    visible       BOOLEAN     NOT NULL DEFAULT TRUE,
    sellable      BOOLEAN     NOT NULL DEFAULT TRUE,
    renewable     BOOLEAN     NOT NULL DEFAULT TRUE,
    capacity      INT         NULL,
    tags          JSON        NOT NULL DEFAULT (JSON_ARRAY()),
    description   TEXT        NOT NULL DEFAULT (''),
    sort          INT         NOT NULL DEFAULT 0,
    UNIQUE KEY uk_name (name),
    CONSTRAINT fk_plan_group FOREIGN KEY (group_id) REFERENCES server_group (id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE plan;
