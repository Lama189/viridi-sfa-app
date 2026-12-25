-- +goose Up
ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_created_by_id_fkey;

-- +goose Down
ALTER TABLE orders
    ADD CONSTRAINT orders_created_by_id_fkey
    FOREIGN KEY (created_by_id) REFERENCES clients(id) ON DELETE RESTRICT NOT VALID;
