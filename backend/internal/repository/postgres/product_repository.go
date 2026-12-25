package postgres

import (
	"context"
	"fmt"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type ProductRepository struct {
	db DB
}

func NewProductRepository(db DB) *ProductRepository {
	return &ProductRepository{db: db}
}

func (r *ProductRepository) Add(ctx context.Context, p *domain.Product) error {
	const q = `
		INSERT INTO products (id, category_id, name, sku, ikpu, package_code, vat_percent, price, volume, weight, items_in_box, photo_id, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`
	_, err := r.db.Exec(ctx, q, p.ID, p.CategoryID, p.Name, p.SKU, p.IKPU, p.PackageCode, p.VATPercent, p.Price, p.Volume, p.Weight, p.ItemsInBox, p.PhotoID, p.IsActive)
	if err != nil {
		return fmt.Errorf("insert product: %w", err)
	}
	return nil
}

func (r *ProductRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Product, error) {
	const q = `SELECT id, category_id, name, sku, ikpu, package_code, vat_percent, price, volume, weight, items_in_box, photo_id, is_active FROM products WHERE id = $1`
	return r.scanOne(r.db.QueryRow(ctx, q, id))
}

func (r *ProductRepository) GetBySKU(ctx context.Context, sku string) (*domain.Product, error) {
	const q = `SELECT id, category_id, name, sku, ikpu, package_code, vat_percent, price, volume, weight, items_in_box, photo_id, is_active FROM products WHERE sku = $1`
	return r.scanOne(r.db.QueryRow(ctx, q, sku))
}

func (r *ProductRepository) ExistsByName(ctx context.Context, name string) (bool, error) {
	const q = `SELECT EXISTS(SELECT 1 FROM products WHERE name = $1)`
	var exists bool
	if err := r.db.QueryRow(ctx, q, name).Scan(&exists); err != nil {
		return false, fmt.Errorf("exists product by name: %w", err)
	}
	return exists, nil
}

func (r *ProductRepository) ListBySKUs(ctx context.Context, skus []string) ([]*domain.Product, error) {
	if len(skus) == 0 {
		return nil, nil
	}
	const q = `SELECT id, category_id, name, sku, ikpu, package_code, vat_percent, price, volume, weight, items_in_box, photo_id, is_active FROM products WHERE sku = ANY($1)`
	return r.scanMany(r.db.Query(ctx, q, skus))
}

func (r *ProductRepository) ListByIDs(ctx context.Context, ids []uuid.UUID) ([]*domain.Product, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	const q = `SELECT id, category_id, name, sku, ikpu, package_code, vat_percent, price, volume, weight, items_in_box, photo_id, is_active FROM products WHERE id = ANY($1)`
	return r.scanMany(r.db.Query(ctx, q, ids))
}

func (r *ProductRepository) ListAll(ctx context.Context, onlyActive bool) ([]*domain.Product, error) {
	q := `SELECT id, category_id, name, sku, ikpu, package_code, vat_percent, price, volume, weight, items_in_box, photo_id, is_active FROM products`
	if onlyActive {
		q += ` WHERE is_active = TRUE`
	}
	q += ` ORDER BY name ASC`
	return r.scanMany(r.db.Query(ctx, q))
}

func (r *ProductRepository) Update(ctx context.Context, p *domain.Product) error {
	const q = `
		UPDATE products
		SET category_id = $2, name = $3, sku = $4, ikpu = $5, package_code = $6, vat_percent = $7, price = $8, volume = $9, weight = $10, items_in_box = $11, photo_id = $12, is_active = $13
		WHERE id = $1`
	_, err := r.db.Exec(ctx, q, p.ID, p.CategoryID, p.Name, p.SKU, p.IKPU, p.PackageCode, p.VATPercent, p.Price, p.Volume, p.Weight, p.ItemsInBox, p.PhotoID, p.IsActive)
	if err != nil {
		return fmt.Errorf("update product: %w", err)
	}
	return nil
}

func (r *ProductRepository) Delete(ctx context.Context, id uuid.UUID) error {
	const q = `DELETE FROM products WHERE id = $1`
	_, err := r.db.Exec(ctx, q, id)
	if err != nil {
		return fmt.Errorf("delete product: %w", err)
	}
	return nil
}

func (r *ProductRepository) scanOne(row pgx.Row) (*domain.Product, error) {
	var p domain.Product
	err := row.Scan(&p.ID, &p.CategoryID, &p.Name, &p.SKU, &p.IKPU, &p.PackageCode, &p.VATPercent, &p.Price, &p.Volume, &p.Weight, &p.ItemsInBox, &p.PhotoID, &p.IsActive)
	if err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("scan product: %w", err)
	}
	return &p, nil
}

func (r *ProductRepository) scanMany(rows pgx.Rows, err error) ([]*domain.Product, error) {
	if err != nil {
		return nil, fmt.Errorf("query products: %w", err)
	}
	defer rows.Close()

	var result []*domain.Product
	for rows.Next() {
		var p domain.Product
		if err := rows.Scan(&p.ID, &p.CategoryID, &p.Name, &p.SKU, &p.IKPU, &p.PackageCode, &p.VATPercent, &p.Price, &p.Volume, &p.Weight, &p.ItemsInBox, &p.PhotoID, &p.IsActive); err != nil {
			return nil, fmt.Errorf("scan product: %w", err)
		}
		result = append(result, &p)
	}
	return result, rows.Err()
}
