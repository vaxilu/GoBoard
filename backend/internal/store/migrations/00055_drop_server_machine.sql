-- +goose Up
ALTER TABLE server DROP FOREIGN KEY fk_server_machine, DROP COLUMN machine_id;

-- +goose Down
ALTER TABLE server
    ADD COLUMN machine_id BIGINT NULL AFTER traffic_reset_at,
    ADD CONSTRAINT fk_server_machine FOREIGN KEY (machine_id) REFERENCES machine (id);
