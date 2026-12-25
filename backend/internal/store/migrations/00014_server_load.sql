-- +goose Up
-- 节点每分钟的使用率，单位为百分比，总量未知时为 NULL。machine_id 是上报时所属的机器。
-- 没有外键，写入时不锁定节点；已删除的节点的记录随过期清理
CREATE TABLE server_load (
    minute     DATETIME NOT NULL,
    server_id  BIGINT   NOT NULL,
    machine_id BIGINT   NULL,
    cpu        DOUBLE   NOT NULL,
    mem        DOUBLE   NULL,
    swap       DOUBLE   NULL,
    disk       DOUBLE   NULL,
    PRIMARY KEY (minute, server_id),
    KEY idx_server (server_id, minute),
    KEY idx_machine (machine_id, minute)
) ENGINE = InnoDB;

-- +goose Down
DROP TABLE server_load;
