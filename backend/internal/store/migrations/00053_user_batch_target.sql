-- +goose Up
-- 批量操作提交时确定的用户，升序，结束后删除。与进度分开存放：每次更新进度，binlog 都会记录整行
CREATE TABLE user_batch_target (
    batch_id BIGINT NOT NULL PRIMARY KEY,
    user_ids JSON   NOT NULL,
    CONSTRAINT fk_batch_target_batch FOREIGN KEY (batch_id) REFERENCES user_batch (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE user_batch_target;
