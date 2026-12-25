-- +goose Up
-- 金额单位为分；discount、commission_rate 为百分比，discount 表示减免的比例。
-- expire_reminded_for 是已提醒过的到期时间，traffic_reminded_reset 是上次流量提醒时的 reset_count，
-- 与当前值不同时才再次提醒。
-- gift_traffic、gift_devices 是 traffic_limit、device_limit 中由礼品卡增加的部分。
-- 流量先用套餐的额度，再用礼品卡的，清零用量时扣除已用掉的礼品卡流量。
-- paid_until 是不含礼品卡天数的到期时间，为 NULL 或晚于 expired_at 时以 expired_at 为准。
-- idx_plan_expiry 用于统计套餐的有效人数
CREATE TABLE user (
    id                     BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    email                  VARCHAR(254) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    password_hash          VARCHAR(72)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    token_version          INT          NOT NULL DEFAULT 0,
    version                INT          NOT NULL DEFAULT 1,
    is_admin               BOOLEAN      NOT NULL DEFAULT FALSE,
    banned                 BOOLEAN      NOT NULL DEFAULT FALSE,
    uuid                   CHAR(36)     CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    subscribe_token        CHAR(32)     CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    plan_id                BIGINT       NULL,
    upload                 BIGINT       NOT NULL DEFAULT 0,
    download               BIGINT       NOT NULL DEFAULT 0,
    traffic_limit          BIGINT       NOT NULL DEFAULT 0,
    speed_limit            INT          NULL,
    device_limit           INT          NULL,
    expired_at             DATETIME     NULL,
    next_reset_at          DATETIME     NULL,
    created_at             DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at             DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    balance                BIGINT       NOT NULL DEFAULT 0,
    commission_balance     BIGINT       NOT NULL DEFAULT 0,
    discount               INT          NULL,
    commission_mode        VARCHAR(16)  NOT NULL DEFAULT 'system',
    commission_rate        INT          NULL,
    inviter_id             BIGINT       NULL,
    telegram_id            BIGINT       NULL,
    remarks                VARCHAR(500) NOT NULL DEFAULT '',
    remind_expire          BOOLEAN      NOT NULL DEFAULT TRUE,
    remind_traffic         BOOLEAN      NOT NULL DEFAULT TRUE,
    last_login_at          DATETIME     NULL,
    last_reset_at          DATETIME     NULL,
    reset_count            INT          NOT NULL DEFAULT 0,
    expire_reminded_for    DATETIME     NULL,
    traffic_reminded_reset INT          NULL,
    gift_traffic           BIGINT       NOT NULL DEFAULT 0,
    gift_devices           INT          NOT NULL DEFAULT 0,
    paid_until             DATETIME     NULL,
    ticket_mailed_at       DATETIME     NULL,
    last_online_at         DATETIME     NULL,
    UNIQUE KEY uk_email (email),
    UNIQUE KEY uk_subscribe_token (subscribe_token),
    UNIQUE KEY uk_telegram (telegram_id),
    KEY idx_next_reset (next_reset_at),
    KEY idx_inviter (inviter_id),
    KEY idx_plan_expiry (plan_id, expired_at),
    KEY idx_admin_telegram (is_admin, telegram_id),
    CONSTRAINT fk_user_plan FOREIGN KEY (plan_id) REFERENCES plan (id),
    CONSTRAINT fk_user_inviter FOREIGN KEY (inviter_id) REFERENCES user (id) ON DELETE SET NULL,
    CONSTRAINT ck_user_balance CHECK (balance >= 0),
    CONSTRAINT ck_user_commission_balance CHECK (commission_balance >= 0),
    CONSTRAINT ck_user_discount CHECK (discount BETWEEN 0 AND 100),
    CONSTRAINT ck_user_commission_rate CHECK (commission_rate BETWEEN 0 AND 100)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE user;
