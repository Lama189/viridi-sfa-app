package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

type RetailPointRepository struct {
	db DB
}

func NewRetailPointRepository(db DB) *RetailPointRepository {
	return &RetailPointRepository{db: db}
}

const retailPointCols = `rp.id, rp.name, rp.legal_name, rp.client_type::text, rp.address, rp.landmark, rp.contact_person, rp.phone_number, rp.inn, rp.checking_account, rp.bank_name, rp.mfo, rp.oked, rp.latitude, rp.longitude, rp.photo_id, rp.is_active, rp.created_by_employee_id`

func (r *RetailPointRepository) Add(ctx context.Context, rp *domain.RetailPoint) error {
	const q = `
		INSERT INTO retail_points (
			id, name, legal_name, client_type, address, landmark, contact_person, phone_number,
			inn, checking_account, bank_name, mfo, oked, latitude, longitude, photo_id, is_active, created_by_employee_id
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)`
	_, err := r.db.Exec(ctx, q,
		rp.ID, rp.Name, rp.LegalName, string(rp.ClientType), rp.Address, rp.Landmark, rp.ContactPerson, rp.PhoneNumber,
		rp.INN, rp.CheckingAccount, rp.BankName, rp.MFO, rp.OKED, rp.Latitude, rp.Longitude, rp.PhotoID, rp.IsActive, rp.CreatedByEmployeeID,
	)
	if err != nil {
		return fmt.Errorf("insert retail point: %w", err)
	}
	return nil
}

func (r *RetailPointRepository) AddMany(ctx context.Context, rps []*domain.RetailPoint) error {
	for _, rp := range rps {
		if err := r.Add(ctx, rp); err != nil {
			return err
		}
	}
	return nil
}

func (r *RetailPointRepository) FindExistingByIdentity(ctx context.Context, identities []domain.RetailPointIdentity) (map[domain.RetailPointIdentity]uuid.UUID, error) {
	result := make(map[domain.RetailPointIdentity]uuid.UUID)
	if len(identities) == 0 {
		return result, nil
	}
	const q = `SELECT id, lower(trim(name)), lower(trim(address)) FROM retail_points`
	rows, err := r.db.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("find existing retail points: %w", err)
	}
	defer rows.Close()

	wanted := make(map[domain.RetailPointIdentity]struct{}, len(identities))
	for _, id := range identities {
		wanted[id] = struct{}{}
	}

	for rows.Next() {
		var id uuid.UUID
		var name, addr string
		if err := rows.Scan(&id, &name, &addr); err != nil {
			return nil, fmt.Errorf("scan retail point identity: %w", err)
		}
		key := domain.RetailPointIdentity{Name: name, Address: addr}
		if _, ok := wanted[key]; ok {
			result[key] = id
		}
	}
	return result, rows.Err()
}

func (r *RetailPointRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.RetailPoint, error) {
	q := `SELECT ` + retailPointCols + ` FROM retail_points rp WHERE rp.id = $1`
	return r.scanOne(ctx, r.db.QueryRow(ctx, q, id))
}

func (r *RetailPointRepository) GetDetailsByID(ctx context.Context, id uuid.UUID) (*domain.RetailPointDetails, error) {
	rp, err := r.GetByID(ctx, id)
	if err != nil || rp == nil {
		return nil, err
	}

	orderRepo := NewOrderRepository(r.db)
	orders, err := orderRepo.ListByRetailPoint(ctx, id, nil)
	if err != nil {
		return nil, err
	}

	debtRepo := NewVisitDebtRepository(r.db)
	debts, err := debtRepo.ListByRetailPoint(ctx, id)
	if err != nil {
		return nil, err
	}

	totalDebt := decimal.Zero
	for _, d := range debts {
		totalDebt = totalDebt.Add(d.Amount)
	}
	rp.TotalDebt = totalDebt

	return &domain.RetailPointDetails{
		RetailPoint: rp,
		Orders:      orders,
		Debts:       debts,
	}, nil
}

func (r *RetailPointRepository) ListAll(ctx context.Context, onlyActive bool) ([]*domain.RetailPoint, error) {
	q := `SELECT ` + retailPointCols + ` FROM retail_points rp`
	if onlyActive {
		q += ` WHERE rp.is_active = TRUE`
	}
	q += ` ORDER BY rp.name ASC`
	return r.queryMany(ctx, q)
}

func (r *RetailPointRepository) ListByEmployee(ctx context.Context, employeeID uuid.UUID, onlyActive bool) ([]*domain.RetailPoint, error) {
	q := `
		SELECT ` + retailPointCols + `
		FROM retail_points rp
		JOIN retail_point_assignments rpa ON rpa.retail_point_id = rp.id
		WHERE rpa.employee_id = $1`
	if onlyActive {
		q += ` AND rp.is_active = TRUE`
	}
	q += ` ORDER BY rp.name ASC`
	return r.queryMany(ctx, q, employeeID)
}

func (r *RetailPointRepository) ListByEmployeeAndWeekday(ctx context.Context, employeeID uuid.UUID, weekday domain.Weekday, onlyActive bool) ([]*domain.RetailPoint, error) {
	q := `
		SELECT ` + retailPointCols + `
		FROM retail_points rp
		JOIN retail_point_assignments rpa ON rpa.retail_point_id = rp.id
		JOIN visit_schedule_rules vsr ON vsr.retail_point_id = rp.id
		WHERE rpa.employee_id = $1 AND vsr.weekday = $2 AND vsr.is_active = TRUE`
	if onlyActive {
		q += ` AND rp.is_active = TRUE`
	}
	q += ` ORDER BY rp.name ASC`
	return r.queryMany(ctx, q, employeeID, int(weekday))
}

func (r *RetailPointRepository) ListByEmployeeAndPlanDate(ctx context.Context, employeeID uuid.UUID, planDate time.Time, onlyActive bool) ([]*domain.RetailPoint, error) {
	q := `
		SELECT ` + retailPointCols + `
		FROM visit_plans vp
		JOIN visit_plan_items vpi ON vpi.visit_plan_id = vp.id
		JOIN retail_points rp ON rp.id = vpi.retail_point_id
		WHERE vp.employee_id = $1 AND vp.plan_date = $2::date`
	if onlyActive {
		q += ` AND rp.is_active = TRUE`
	}
	q += ` ORDER BY vpi."order" ASC`
	return r.queryMany(ctx, q, employeeID, planDate)
}

func (r *RetailPointRepository) ListPaginated(ctx context.Context, onlyActive bool, limit, offset int) ([]*domain.RetailPoint, error) {
	q := `SELECT ` + retailPointCols + ` FROM retail_points rp`
	if onlyActive {
		q += ` WHERE rp.is_active = TRUE`
	}
	q += ` ORDER BY rp.name ASC, rp.id ASC LIMIT $1 OFFSET $2`
	return r.queryMany(ctx, q, limit, offset)
}

func (r *RetailPointRepository) ListDebtors(ctx context.Context, employeeID *uuid.UUID, limit, offset int) ([]*uow.RetailPointDebtor, error) {
	conds := []string{"rp.is_active"}
	var args []any
	idx := 1

	if employeeID != nil {
		conds = append(conds, fmt.Sprintf("rpa.employee_id = $%d", idx))
		args = append(args, *employeeID)
		idx++
	}

	q := fmt.Sprintf(`
		SELECT rp.id, rp.name, rp.address, rp.contact_person, rp.phone_number, rp.latitude, rp.longitude,
		       COALESCE(SUM(vd.amount), 0) AS total_debt, COUNT(vd.id) AS debts_count
		FROM retail_points rp
		JOIN visits v ON v.retail_point_id = rp.id
		JOIN visit_debts vd ON vd.visit_id = v.id
		LEFT JOIN retail_point_assignments rpa ON rpa.retail_point_id = rp.id
		WHERE %s
		GROUP BY rp.id
		HAVING COALESCE(SUM(vd.amount), 0) > 0
		ORDER BY total_debt DESC, rp.id
		LIMIT $%d OFFSET $%d`, strings.Join(conds, " AND "), idx, idx+1)
	args = append(args, limit, offset)

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list debtors: %w", err)
	}
	defer rows.Close()

	var result []*uow.RetailPointDebtor
	for rows.Next() {
		var short domain.RetailPointShort
		var totalDebt decimal.Decimal
		var debtsCount int
		if err := rows.Scan(
			&short.ID, &short.Name, &short.Address,
			&short.ContactPerson, &short.PhoneNumber, &short.Latitude, &short.Longitude,
			&totalDebt, &debtsCount,
		); err != nil {
			return nil, fmt.Errorf("scan debtor: %w", err)
		}
		result = append(result, &uow.RetailPointDebtor{
			RetailPoint: &short,
			TotalDebt:   totalDebt,
			DebtsCount:  debtsCount,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list debtors: %w", err)
	}
	if err := r.loadDebts(ctx, result); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *RetailPointRepository) loadDebts(ctx context.Context, debtors []*uow.RetailPointDebtor) error {
	if len(debtors) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(debtors))
	byPoint := make(map[uuid.UUID]*uow.RetailPointDebtor, len(debtors))
	for _, d := range debtors {
		ids = append(ids, d.RetailPoint.ID)
		byPoint[d.RetailPoint.ID] = d
	}

	const q = `
		SELECT v.retail_point_id, vd.id, vd.visit_id, vd.amount, vd.comment, vd.created_at
		FROM visit_debts vd
		JOIN visits v ON v.id = vd.visit_id
		WHERE v.retail_point_id = ANY($1)
		ORDER BY vd.created_at DESC, vd.id`
	rows, err := r.db.Query(ctx, q, ids)
	if err != nil {
		return fmt.Errorf("list debtors debts: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var pointID uuid.UUID
		var debt domain.VisitDebt
		if err := rows.Scan(&pointID, &debt.ID, &debt.VisitID, &debt.Amount, &debt.Comment, &debt.CreatedAt); err != nil {
			return fmt.Errorf("scan debtor debt: %w", err)
		}
		debtor := byPoint[pointID]
		debtor.Debts = append(debtor.Debts, &debt)
	}
	return rows.Err()
}

func (r *RetailPointRepository) ListByIDs(ctx context.Context, ids []uuid.UUID) ([]*domain.RetailPoint, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	q := `SELECT ` + retailPointCols + ` FROM retail_points rp WHERE rp.id = ANY($1)`
	return r.queryMany(ctx, q, ids)
}

func (r *RetailPointRepository) Update(ctx context.Context, rp *domain.RetailPoint) error {
	const q = `
		UPDATE retail_points
		SET name = $2, legal_name = $3, client_type = $4, address = $5, landmark = $6,
		    contact_person = $7, phone_number = $8, inn = $9, checking_account = $10,
		    bank_name = $11, mfo = $12, oked = $13, latitude = $14, longitude = $15,
		    photo_id = $16, is_active = $17, created_by_employee_id = $18
		WHERE id = $1`
	_, err := r.db.Exec(ctx, q,
		rp.ID, rp.Name, rp.LegalName, string(rp.ClientType), rp.Address, rp.Landmark,
		rp.ContactPerson, rp.PhoneNumber, rp.INN, rp.CheckingAccount,
		rp.BankName, rp.MFO, rp.OKED, rp.Latitude, rp.Longitude,
		rp.PhotoID, rp.IsActive, rp.CreatedByEmployeeID,
	)
	if err != nil {
		return fmt.Errorf("update retail point: %w", err)
	}
	return nil
}

func (r *RetailPointRepository) Delete(ctx context.Context, id uuid.UUID) error {
	const q = `DELETE FROM retail_points WHERE id = $1`
	_, err := r.db.Exec(ctx, q, id)
	if err != nil {
		return fmt.Errorf("delete retail point: %w", err)
	}
	return nil
}

func (r *RetailPointRepository) scanOne(ctx context.Context, row pgx.Row) (*domain.RetailPoint, error) {
	var rp domain.RetailPoint
	var ctStr string
	err := row.Scan(
		&rp.ID, &rp.Name, &rp.LegalName, &ctStr, &rp.Address, &rp.Landmark, &rp.ContactPerson, &rp.PhoneNumber,
		&rp.INN, &rp.CheckingAccount, &rp.BankName, &rp.MFO, &rp.OKED, &rp.Latitude, &rp.Longitude, &rp.PhotoID, &rp.IsActive, &rp.CreatedByEmployeeID,
	)
	if err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("scan retail point: %w", err)
	}
	rp.ClientType = domain.ClientType(ctStr)
	if err := r.loadTotalDebts(ctx, []*domain.RetailPoint{&rp}); err != nil {
		return nil, err
	}
	return &rp, nil
}

func (r *RetailPointRepository) queryMany(ctx context.Context, q string, args ...any) ([]*domain.RetailPoint, error) {
	points, err := r.scanMany(r.db.Query(ctx, q, args...))
	if err != nil {
		return nil, err
	}
	if err := r.loadTotalDebts(ctx, points); err != nil {
		return nil, err
	}
	return points, nil
}

func (r *RetailPointRepository) loadTotalDebts(ctx context.Context, points []*domain.RetailPoint) error {
	if len(points) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(points))
	byID := make(map[uuid.UUID]*domain.RetailPoint, len(points))
	for _, p := range points {
		ids = append(ids, p.ID)
		byID[p.ID] = p
	}
	const q = `
		SELECT v.retail_point_id, SUM(vd.amount)
		FROM visit_debts vd
		JOIN visits v ON v.id = vd.visit_id
		WHERE v.retail_point_id = ANY($1)
		GROUP BY v.retail_point_id`
	rows, err := r.db.Query(ctx, q, ids)
	if err != nil {
		return fmt.Errorf("query retail point debts: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var total decimal.Decimal
		if err := rows.Scan(&id, &total); err != nil {
			return fmt.Errorf("scan retail point debt: %w", err)
		}
		byID[id].TotalDebt = total
	}
	return rows.Err()
}

func (r *RetailPointRepository) scanMany(rows pgx.Rows, err error) ([]*domain.RetailPoint, error) {
	if err != nil {
		return nil, fmt.Errorf("query retail points: %w", err)
	}
	defer rows.Close()

	var result []*domain.RetailPoint
	for rows.Next() {
		var rp domain.RetailPoint
		var ctStr string
		if err := rows.Scan(
			&rp.ID, &rp.Name, &rp.LegalName, &ctStr, &rp.Address, &rp.Landmark, &rp.ContactPerson, &rp.PhoneNumber,
			&rp.INN, &rp.CheckingAccount, &rp.BankName, &rp.MFO, &rp.OKED, &rp.Latitude, &rp.Longitude, &rp.PhotoID, &rp.IsActive, &rp.CreatedByEmployeeID,
		); err != nil {
			return nil, fmt.Errorf("scan retail point: %w", err)
		}
		rp.ClientType = domain.ClientType(ctStr)
		result = append(result, &rp)
	}
	return result, rows.Err()
}
