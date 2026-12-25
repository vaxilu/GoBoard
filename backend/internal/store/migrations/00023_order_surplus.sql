-- +goose Up
-- 更换套餐的订单 order_id 用旧订单 source_id 的剩余价值折抵
CREATE TABLE order_surplus (
    order_id  BIGINT NOT NULL,
    source_id BIGINT NOT NULL,
    PRIMARY KEY (order_id, source_id),
    CONSTRAINT fk_surplus_order FOREIGN KEY (order_id) REFERENCES orders (id) ON DELETE CASCADE,
    CONSTRAINT fk_surplus_source FOREIGN KEY (source_id) REFERENCES orders (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE order_surplus;
