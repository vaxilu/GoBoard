-- +goose Up
-- 群发指定的用户，升序，结束后删除。按其他范围群发时没有对应的行
CREATE TABLE mail_broadcast_target (
    broadcast_id BIGINT NOT NULL PRIMARY KEY,
    user_ids     JSON   NOT NULL,
    CONSTRAINT fk_broadcast_target_broadcast FOREIGN KEY (broadcast_id) REFERENCES mail_broadcast (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE mail_broadcast_target;
