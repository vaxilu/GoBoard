-- +goose Up
-- 用户每次发起支付一行。checkout_no 是交给支付平台的商户订单号，每次都不同，回调凭它对应到这一行；
-- notify_url 是当时交给平台的回调地址，部分平台的签名包含它。amount 是含手续费的应付金额（分），charge 是折算成 currency 后向支付平台请求的金额。
-- reference 是支付平台返回的单号，没有时为空；kind 为 redirect 或 qrcode，target 是跳转地址或二维码内容。
CREATE TABLE payment_checkout (
    id              BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    order_id        BIGINT       NOT NULL,
    payment_id      BIGINT       NOT NULL,
    checkout_no     VARCHAR(32)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    notify_url      VARCHAR(512) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    amount          BIGINT       NOT NULL,
    handling_amount BIGINT       NOT NULL,
    currency        VARCHAR(16)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    charge          VARCHAR(40)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    reference       VARCHAR(128) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
    kind            VARCHAR(16)  CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    target          TEXT         NOT NULL,
    created_at      DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    expires_at      DATETIME     NULL,
    UNIQUE KEY uk_checkout_no (checkout_no),
    KEY idx_order (order_id, payment_id),
    KEY idx_reference (payment_id, reference),
    KEY idx_payment (payment_id, created_at),
    CONSTRAINT fk_checkout_order FOREIGN KEY (order_id) REFERENCES orders (id),
    CONSTRAINT fk_checkout_payment FOREIGN KEY (payment_id) REFERENCES payment (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE payment_checkout;
