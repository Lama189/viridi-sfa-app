-- +goose Up
-- orders.created_by_id holds either a client or an employee id, so it cannot reference clients only.
-- The order service checks that the creator exists.
ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_created_by_id_fkey;

-- +goose Down
-- NOT VALID: orders already created by employees would otherwise block the rollback.
ALTER TABLE orders
    ADD CONSTRAINT orders_created_by_id_fkey
    FOREIGN KEY (created_by_id) REFERENCES clients(id) ON DELETE RESTRICT NOT VALID;
