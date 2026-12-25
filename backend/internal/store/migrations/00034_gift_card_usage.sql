-- +goose Up
-- 每次兑换一行，用户删除后保留。reward、plan_name、plan_days 是实际发放的奖励，没有赠送套餐时 plan_name 为空；inviter_reward 是邀请人得到的部分。
-- reset_log_id 只在赠送套餐时大于 0，是当时该用户最后一条重置记录的 ID，更早完成的订单不再属于当前订阅。
-- idx_code 用于查找每个兑换码最近一次使用，可多次使用的码可能有大量记录
CREATE TABLE gift_card_usage (
    id             BIGINT      NOT NULL AUTO_INCREMENT PRIMARY KEY,
    code_id        BIGINT      NOT NULL,
    template_id    BIGINT      NOT NULL,
    user_id        BIGINT      NULL,
    reward         JSON        NOT NULL,
    plan_name      VARCHAR(64) NOT NULL DEFAULT '',
    plan_days      INT         NULL,
    bonus_percent  INT         NOT NULL,
    inviter_id     BIGINT      NULL,
    inviter_reward JSON        NOT NULL,
    reset_log_id   BIGINT      NOT NULL DEFAULT 0,
    created_at     DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_code_user (code_id, user_id),
    KEY idx_user (user_id, id),
    KEY idx_template (template_id),
    KEY idx_inviter (inviter_id),
    KEY idx_created (created_at),
    KEY idx_code (code_id, id),
    CONSTRAINT fk_gift_usage_code FOREIGN KEY (code_id) REFERENCES gift_card_code (id),
    CONSTRAINT fk_gift_usage_template FOREIGN KEY (template_id) REFERENCES gift_card_template (id),
    CONSTRAINT fk_gift_usage_user FOREIGN KEY (user_id) REFERENCES user (id) ON DELETE SET NULL,
    CONSTRAINT fk_gift_usage_inviter FOREIGN KEY (inviter_id) REFERENCES user (id) ON DELETE SET NULL
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE gift_card_usage;
