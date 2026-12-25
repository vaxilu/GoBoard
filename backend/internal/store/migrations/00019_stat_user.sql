-- +goose Up
-- upload、download 为实际流量，charged 为乘过倍率、计入用户额度的流量。
-- 动态倍率使同一天同一节点的流量可能有多个倍率，各占一行
CREATE TABLE stat_user (
    user_id      BIGINT NOT NULL,
    date         DATE   NOT NULL,
    server_id    BIGINT NOT NULL,
    rate_percent INT    NOT NULL DEFAULT 100,
    upload       BIGINT NOT NULL,
    download     BIGINT NOT NULL,
    charged      BIGINT NOT NULL,
    PRIMARY KEY (user_id, date, server_id, rate_percent),
    KEY idx_date (date)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE stat_user;
