-- +goose Up
-- dedupe_key 只在等待执行期间占用，开始执行或结束后为 NULL。priority 越大越先执行，取值见 service.JobPriority。
-- started_at 是最近一次开始执行的时间，与 run_at、finished_at 相减得到等待和执行的时长
CREATE TABLE job (
    id          BIGINT        NOT NULL AUTO_INCREMENT PRIMARY KEY,
    kind        VARCHAR(64)   CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    dedupe_key  VARCHAR(128)  CHARACTER SET ascii COLLATE ascii_bin NULL,
    payload     JSON          NOT NULL,
    status      VARCHAR(16)   NOT NULL DEFAULT 'pending',
    priority    TINYINT       NOT NULL DEFAULT 0,
    attempts    INT           NOT NULL DEFAULT 0,
    run_at      DATETIME(3)   NOT NULL,
    lease_until DATETIME(3)   NULL,
    started_at  DATETIME(3)   NULL,
    last_error  VARCHAR(1000) NOT NULL DEFAULT '',
    created_at  DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP,
    finished_at DATETIME(3)   NULL,
    UNIQUE KEY uk_dedupe (kind, dedupe_key),
    KEY idx_run (status, run_at),
    KEY idx_finished (status, finished_at),
    KEY idx_priority (status, priority, run_at)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE job;
