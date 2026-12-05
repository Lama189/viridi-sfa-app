-- +goose Up
-- +goose StatementBegin
DO $$ BEGIN
    CREATE TYPE employee_role AS ENUM ('ADMIN', 'AGENT', 'WAREHOUSE_WORKER');
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

DO $$ BEGIN
    CREATE TYPE visit_plan_status AS ENUM ('PLANNED', 'COMPLETED', 'CANCELLED');
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

DO $$ BEGIN
    CREATE TYPE client_type AS ENUM ('B', 'C');
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

DO $$ BEGIN
    CREATE TYPE stock_transaction_type_enum AS ENUM (
        'RECEIPT',
        'RESERVATION',
        'CANCEL_RESERVATION',
        'SALE',
        'WRITEOFF',
        'RETURN',
        'ADJUSTMENT'
    );
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

DO $$ BEGIN
    CREATE TYPE transaction_actor_type_enum AS ENUM ('EMPLOYEE', 'CLIENT', 'SYSTEM');
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

DO $$ BEGIN
    CREATE TYPE visit_plan_item_status AS ENUM ('PENDING', 'COMPLETED', 'CANCELLED');
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

DO $$ BEGIN
    CREATE TYPE visit_status AS ENUM ('IN_PROGRESS', 'COMPLETED', 'CANCELLED');
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

DO $$ BEGIN
    CREATE TYPE order_status AS ENUM (
        'PENDING',
        'CONFIRMED',
        'ASSEMBLY_STARTED',
        'ASSEMBLED',
        'LOADED',
        'SHIPPED',
        'DELIVERED',
        'CANCELLED'
    );
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

CREATE TABLE IF NOT EXISTS categories (
    id UUID PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    is_active BOOLEAN NOT NULL
);

CREATE TABLE IF NOT EXISTS clients (
    id UUID PRIMARY KEY,
    phone VARCHAR(20) NOT NULL,
    password_hash VARCHAR(255),
    full_name VARCHAR(100) NOT NULL,
    telegram_chat_id BIGINT,
    is_active BOOLEAN NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS ix_clients_phone ON clients (phone);
CREATE UNIQUE INDEX IF NOT EXISTS ix_clients_telegram_chat_id ON clients (telegram_chat_id);

CREATE TABLE IF NOT EXISTS employees (
    id UUID PRIMARY KEY,
    phone VARCHAR(20) NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    role employee_role NOT NULL,
    full_name VARCHAR(100) NOT NULL,
    is_active BOOLEAN NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS ix_employees_phone ON employees (phone);

CREATE TABLE IF NOT EXISTS outbox_messages (
    id UUID PRIMARY KEY,
    event_type VARCHAR(255) NOT NULL,
    aggregate_type VARCHAR(255) NOT NULL,
    aggregate_id UUID NOT NULL,
    payload JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    processed_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS warehouses (
    id UUID PRIMARY KEY,
    name VARCHAR(100) NOT NULL UNIQUE,
    address VARCHAR,
    is_active BOOLEAN NOT NULL
);

CREATE TABLE IF NOT EXISTS employee_devices (
    id UUID PRIMARY KEY,
    employee_id UUID NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    fcm_token VARCHAR(512) NOT NULL,
    device_type VARCHAR(50) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ix_employee_devices_employee_id ON employee_devices (employee_id);
CREATE UNIQUE INDEX IF NOT EXISTS ix_employee_devices_fcm_token ON employee_devices (fcm_token);

CREATE TABLE IF NOT EXISTS media_objects (
    id UUID PRIMARY KEY,
    bucket VARCHAR(255) NOT NULL,
    original_object_name VARCHAR(512) NOT NULL,
    thumbnail_object_name VARCHAR(512),
    content_type VARCHAR(127) NOT NULL,
    size BIGINT NOT NULL,
    original_filename VARCHAR(255) NOT NULL,
    uploaded_by UUID NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS notifications (
    id UUID PRIMARY KEY,
    employee_id UUID NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    title VARCHAR(255) NOT NULL,
    body TEXT NOT NULL,
    notification_type VARCHAR(100) NOT NULL,
    payload JSONB NOT NULL,
    is_read BOOLEAN NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    read_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_notifications_employee_id ON notifications (employee_id);
CREATE INDEX IF NOT EXISTS idx_notifications_is_read ON notifications (is_read);

CREATE TABLE IF NOT EXISTS products (
    id UUID PRIMARY KEY,
    category_id UUID NOT NULL REFERENCES categories(id) ON DELETE RESTRICT,
    name VARCHAR(150) NOT NULL,
    sku VARCHAR(64),
    price NUMERIC(15, 2) NOT NULL,
    volume NUMERIC(10, 3) NOT NULL,
    weight NUMERIC(10, 3) NOT NULL,
    items_in_box INTEGER NOT NULL,
    photo_id UUID REFERENCES media_objects(id) ON DELETE SET NULL,
    is_active BOOLEAN NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS ix_products_sku ON products (sku);

CREATE TABLE IF NOT EXISTS visit_plans (
    id UUID PRIMARY KEY,
    employee_id UUID NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    plan_date DATE NOT NULL,
    status visit_plan_status NOT NULL,
    CONSTRAINT uq_visit_plan_employee_date UNIQUE (employee_id, plan_date)
);

CREATE TABLE IF NOT EXISTS retail_points (
    id UUID PRIMARY KEY,
    name VARCHAR(150) NOT NULL,
    legal_name VARCHAR(150),
    client_type client_type NOT NULL,
    address TEXT NOT NULL,
    landmark TEXT,
    contact_person VARCHAR(100),
    phone_number VARCHAR(20),
    inn VARCHAR(9),
    checking_account VARCHAR(20),
    bank_name VARCHAR(150),
    mfo VARCHAR(5),
    oked VARCHAR(5),
    latitude NUMERIC(9, 6),
    longitude NUMERIC(9, 6),
    photo_id UUID REFERENCES media_objects(id) ON DELETE SET NULL,
    is_active BOOLEAN NOT NULL,
    created_by_employee_id UUID REFERENCES employees(id) ON DELETE SET NULL
);

CREATE TABLE IF NOT EXISTS stock_transactions (
    id UUID PRIMARY KEY,
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    product_id UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    quantity_delta INTEGER NOT NULL,
    transaction_type stock_transaction_type_enum NOT NULL,
    reference_type VARCHAR(50) NOT NULL,
    reference_id UUID NOT NULL,
    actor_type transaction_actor_type_enum NOT NULL,
    created_by_id UUID,
    created_at TIMESTAMP NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_stock_tx_warehouse_product_created
    ON stock_transactions (warehouse_id, product_id, created_at);

CREATE TABLE IF NOT EXISTS stocks (
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    quantity INTEGER NOT NULL,
    reserved_quantity INTEGER NOT NULL,
    PRIMARY KEY (warehouse_id, product_id),
    CONSTRAINT ck_stock_quantity_positive CHECK (quantity >= 0),
    CONSTRAINT ck_stock_reserved_le_quantity CHECK (reserved_quantity <= quantity),
    CONSTRAINT ck_stock_reserved_quantity_positive CHECK (reserved_quantity >= 0)
);

CREATE TABLE IF NOT EXISTS retail_point_assignments (
    id UUID PRIMARY KEY,
    retail_point_id UUID NOT NULL UNIQUE REFERENCES retail_points(id) ON DELETE CASCADE,
    employee_id UUID REFERENCES employees(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_retail_point_assignment_employee
    ON retail_point_assignments (employee_id);

CREATE TABLE IF NOT EXISTS retail_point_invite_codes (
    id UUID PRIMARY KEY,
    retail_point_id UUID NOT NULL REFERENCES retail_points(id) ON DELETE CASCADE,
    encrypted_code VARCHAR(512) NOT NULL,
    code_hash VARCHAR(64) NOT NULL UNIQUE,
    is_active BOOLEAN NOT NULL,
    last_activated_client_id UUID REFERENCES clients(id) ON DELETE SET NULL,
    last_activated_at TIMESTAMPTZ,
    created_by_employee_id UUID NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_active_invite_per_retail_point
    ON retail_point_invite_codes (retail_point_id)
    WHERE is_active = TRUE;

CREATE TABLE IF NOT EXISTS retail_point_members (
    id UUID PRIMARY KEY,
    retail_point_id UUID NOT NULL REFERENCES retail_points(id) ON DELETE CASCADE,
    client_id UUID NOT NULL REFERENCES clients(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS visit_plan_items (
    id UUID PRIMARY KEY,
    visit_plan_id UUID NOT NULL REFERENCES visit_plans(id) ON DELETE CASCADE,
    retail_point_id UUID NOT NULL REFERENCES retail_points(id) ON DELETE RESTRICT,
    "order" INTEGER NOT NULL,
    status visit_plan_item_status NOT NULL,
    CONSTRAINT ck_visit_plan_item_order_non_negative CHECK ("order" >= 0),
    CONSTRAINT uq_visit_plan_item_point UNIQUE (visit_plan_id, retail_point_id)
);

CREATE TABLE IF NOT EXISTS visit_schedule_rules (
    id UUID PRIMARY KEY,
    retail_point_id UUID NOT NULL REFERENCES retail_points(id) ON DELETE CASCADE,
    weekday INTEGER NOT NULL,
    is_active BOOLEAN NOT NULL,
    CONSTRAINT uq_visit_schedule_rule_point_weekday UNIQUE (retail_point_id, weekday)
);

CREATE TABLE IF NOT EXISTS visits (
    id UUID PRIMARY KEY,
    employee_id UUID NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    retail_point_id UUID NOT NULL REFERENCES retail_points(id) ON DELETE RESTRICT,
    status visit_status NOT NULL,
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS orders (
    id UUID PRIMARY KEY,
    warehouse_id UUID NOT NULL REFERENCES warehouses(id) ON DELETE RESTRICT,
    created_by_id UUID NOT NULL REFERENCES clients(id) ON DELETE RESTRICT,
    retail_point_id UUID NOT NULL REFERENCES retail_points(id) ON DELETE RESTRICT,
    source_visit_id UUID REFERENCES visits(id) ON DELETE SET NULL,
    planned_visit_id UUID REFERENCES visit_plans(id) ON DELETE SET NULL,
    actual_visit_id UUID REFERENCES visits(id) ON DELETE SET NULL,
    status order_status NOT NULL,
    total_amount NUMERIC(15, 2) NOT NULL,
    total_volume NUMERIC(10, 3) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS visit_debts (
    id UUID PRIMARY KEY,
    visit_id UUID NOT NULL REFERENCES visits(id) ON DELETE CASCADE,
    amount NUMERIC(12, 2) NOT NULL,
    comment TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS visit_media (
    id UUID PRIMARY KEY,
    visit_id UUID NOT NULL REFERENCES visits(id) ON DELETE CASCADE,
    media_id UUID NOT NULL REFERENCES media_objects(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS order_items (
    id UUID PRIMARY KEY,
    order_id UUID NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    quantity INTEGER NOT NULL,
    price_at_order NUMERIC(15, 2) NOT NULL,
    total_volume NUMERIC(10, 3) NOT NULL,
    CONSTRAINT ck_order_item_quantity_positive CHECK (quantity > 0)
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS order_items;
DROP TABLE IF EXISTS visit_media;
DROP TABLE IF EXISTS visit_debts;
DROP TABLE IF EXISTS orders;
DROP TABLE IF EXISTS visits;
DROP TABLE IF EXISTS visit_schedule_rules;
DROP TABLE IF EXISTS visit_plan_items;
DROP TABLE IF EXISTS retail_point_members;
DROP TABLE IF EXISTS retail_point_invite_codes;
DROP TABLE IF EXISTS retail_point_assignments;
DROP TABLE IF EXISTS stocks;
DROP TABLE IF EXISTS stock_transactions;
DROP TABLE IF EXISTS retail_points;
DROP TABLE IF EXISTS visit_plans;
DROP TABLE IF EXISTS products;
DROP TABLE IF EXISTS notifications;
DROP TABLE IF EXISTS media_objects;
DROP TABLE IF EXISTS employee_devices;
DROP TABLE IF EXISTS warehouses;
DROP TABLE IF EXISTS outbox_messages;
DROP TABLE IF EXISTS employees;
DROP TABLE IF EXISTS clients;
DROP TABLE IF EXISTS categories;

DROP TYPE IF EXISTS order_status;
DROP TYPE IF EXISTS visit_status;
DROP TYPE IF EXISTS visit_plan_item_status;
DROP TYPE IF EXISTS transaction_actor_type_enum;
DROP TYPE IF EXISTS stock_transaction_type_enum;
DROP TYPE IF EXISTS client_type;
DROP TYPE IF EXISTS visit_plan_status;
DROP TYPE IF EXISTS employee_role;
-- +goose StatementEnd
