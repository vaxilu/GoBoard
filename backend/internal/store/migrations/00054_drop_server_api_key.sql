-- +goose Up
-- 全部节点使用系统设置中的对接密钥
ALTER TABLE server DROP COLUMN api_key;

-- +goose Down
ALTER TABLE server ADD COLUMN api_key CHAR(43) CHARACTER SET ascii COLLATE ascii_bin NOT NULL AFTER enabled;
