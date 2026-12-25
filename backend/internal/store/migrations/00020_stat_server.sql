-- +goose Up
CREATE TABLE stat_server (
    date      DATE   NOT NULL,
    server_id BIGINT NOT NULL,
    upload    BIGINT NOT NULL,
    download  BIGINT NOT NULL,
    PRIMARY KEY (date, server_id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE stat_server;
