-- +goose Up
-- 金额单位为分，恒有 price = coupon_discount + user_discount + (surplus_amount - surplus_credit) + balance_amount + total_amount。
-- plan_name、price 是下单时的快照；user_email 在删除用户时更新为当时的邮箱，用户删除后 user_id 为 NULL。
-- idempotency_key 由客户端生成，同一用户重复提交时返回已有的订单，管理员分配的订单为 NULL。
-- carried_traffic 是开通时没有清零、从此前带入的已用流量，计算这一单的折抵时不计入。
-- reset_log_id 是开通完成时该用户最后一条重置记录的 ID，之后的记录才属于这一单，没有记录时为 0。
-- started_at 是这一单的时间实际开始的时刻，续费时为当时的到期时间，之后随有效期的改动移动，
-- 为 NULL 时从上一单结束的时刻推算。
-- commission_status：pending 待确认、paid 已发放、invalid 无效，没有佣金时为 NULL。
-- inviter_id 不设外键：保存订单时已锁定买家，外键检查会再锁邀请人，与按 ID 升序锁定用户的顺序冲突。
-- 邀请人删除后 inviter_id 保留，用户 ID 不会重复使用。
-- 外键所用的索引不能包含会变化的列：更新 status 时 InnoDB 会再锁套餐，与先套餐后用户的加锁顺序相反。
CREATE TABLE orders (
    id                BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    order_no          VARCHAR(32)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    user_id           BIGINT       NULL,
    user_email        VARCHAR(254) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    plan_id           BIGINT       NOT NULL,
    plan_name         VARCHAR(64)  NOT NULL,
    idempotency_key   VARCHAR(64)  CHARACTER SET ascii COLLATE ascii_bin NULL,
    type              VARCHAR(16)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    period            VARCHAR(16)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    status            VARCHAR(16)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    price             BIGINT       NOT NULL,
    coupon_id         BIGINT       NULL,
    coupon_discount   BIGINT       NOT NULL DEFAULT 0,
    user_discount     BIGINT       NOT NULL DEFAULT 0,
    surplus_amount    BIGINT       NOT NULL DEFAULT 0,
    surplus_credit    BIGINT       NOT NULL DEFAULT 0,
    balance_amount    BIGINT       NOT NULL DEFAULT 0,
    total_amount      BIGINT       NOT NULL,
    handling_amount   BIGINT       NOT NULL DEFAULT 0,
    carried_traffic   BIGINT       NOT NULL DEFAULT 0,
    reset_log_id      BIGINT       NOT NULL DEFAULT 0,
    payment_id        BIGINT       NULL,
    inviter_id        BIGINT       NULL,
    commission_status VARCHAR(16)  CHARACTER SET ascii COLLATE ascii_bin NULL,
    commission_amount BIGINT       NOT NULL DEFAULT 0,
    commission_paid   BIGINT       NOT NULL DEFAULT 0,
    created_at        DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at        DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    paid_at           DATETIME     NULL,
    completed_at      DATETIME     NULL,
    started_at        DATETIME     NULL,
    UNIQUE KEY uk_order_no (order_no),
    UNIQUE KEY uk_user_key (user_id, idempotency_key),
    KEY idx_user (user_id, status),
    KEY idx_plan (plan_id),
    KEY idx_unfinished (status, plan_id),
    KEY idx_status (status, created_at),
    KEY idx_inviter (inviter_id),
    KEY idx_commission (commission_status, completed_at),
    KEY idx_payment (payment_id),
    CONSTRAINT fk_orders_user FOREIGN KEY (user_id) REFERENCES user (id) ON DELETE SET NULL,
    CONSTRAINT fk_orders_plan FOREIGN KEY (plan_id) REFERENCES plan (id),
    CONSTRAINT ck_orders_not_negative CHECK (LEAST(price, coupon_discount, user_discount, surplus_amount, surplus_credit,
        balance_amount, total_amount, handling_amount, commission_amount, commission_paid) >= 0),
    CONSTRAINT ck_orders_sum CHECK (price = coupon_discount + user_discount + surplus_amount - surplus_credit
        + balance_amount + total_amount),
    CONSTRAINT ck_orders_commission CHECK (commission_paid <= commission_amount AND commission_amount <= total_amount)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE orders;
