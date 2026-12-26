-- +goose Up
-- 首次启动时写入 server，空库执行迁移时还没有这条记录。
INSERT INTO setting (name, value)
SELECT 'appearance', JSON_OBJECT('theme_color', 'default')
FROM setting AS s
LEFT JOIN setting AS a ON a.name = 'appearance'
WHERE s.name = 'server' AND a.name IS NULL;

-- +goose Down
-- 不能区分站长保存的设置与迁移填入的默认值。
SELECT 1;
