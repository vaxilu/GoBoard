-- +goose Up
ALTER TABLE server_load DROP KEY idx_machine, DROP COLUMN machine_id;

-- +goose Down
ALTER TABLE server_load
    ADD COLUMN machine_id BIGINT NULL AFTER server_id,
    ADD KEY idx_machine (machine_id, minute);
