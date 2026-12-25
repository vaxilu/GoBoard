-- +goose Up
-- 只有一行，新建和复制节点的事务最先锁定它，使名称与最大节点 ID 依次读取
CREATE TABLE server_lock (
    id TINYINT PRIMARY KEY
);

-- +goose Down
DROP TABLE server_lock;
