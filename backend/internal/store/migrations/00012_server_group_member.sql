-- +goose Up
CREATE TABLE server_group_member (
    server_id BIGINT NOT NULL,
    group_id  BIGINT NOT NULL,
    PRIMARY KEY (server_id, group_id),
    CONSTRAINT fk_member_server FOREIGN KEY (server_id) REFERENCES server (id) ON DELETE CASCADE,
    CONSTRAINT fk_member_group FOREIGN KEY (group_id) REFERENCES server_group (id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE server_group_member;
