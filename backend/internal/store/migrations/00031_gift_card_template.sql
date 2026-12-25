-- +goose Up
-- type：general 通用，plan 赠送套餐，mystery 从 pool 中按权重随机抽取一项。
-- plan_days 是赠送套餐的天数，NULL 表示长期有效；reward 是固定奖励；rules 是兑换条件、次数限制与节日倍数。
-- sort 小的排在前面。theme_color 是预设主题的名称，为空时使用站点的主题色
CREATE TABLE gift_card_template (
    id             BIGINT        NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name           VARCHAR(64)   NOT NULL,
    description    VARCHAR(500)  NOT NULL,
    type           VARCHAR(16)   CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    enabled        BOOLEAN       NOT NULL,
    plan_id        BIGINT        NULL,
    plan_days      INT           NULL,
    reward         JSON          NOT NULL,
    pool           JSON          NOT NULL,
    rules          JSON          NOT NULL,
    created_at     DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at     DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    sort           INT           NOT NULL DEFAULT 0,
    icon_url       VARCHAR(2048) NOT NULL DEFAULT '',
    background_url VARCHAR(2048) NOT NULL DEFAULT '',
    theme_color    VARCHAR(16)   CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
    KEY idx_plan (plan_id),
    CONSTRAINT fk_gift_template_plan FOREIGN KEY (plan_id) REFERENCES plan (id)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4;

-- +goose Down
DROP TABLE gift_card_template;
