package repo

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/bigxxby/review/contracts"
	"github.com/bigxxby/review/domain"
)

// OrderRepo is the concrete SQL implementation of contracts.OrderRepository.
type OrderRepo struct {
	db *sql.DB
}

func NewOrderRepo(db *sql.DB) *OrderRepo {
	return &OrderRepo{db: db}
}

// queryable abstracts *sql.DB and *sql.Tx for shared query logic.
type queryable interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// txRepo wraps a *sql.Tx and implements contracts.OrderRepository.
type txRepo struct {
	tx *sql.Tx
}

func (r *OrderRepo) Retrieve(ctx context.Context, orderID string) (*domain.Order, error) {
	return retrieve(ctx, r.db, orderID)
}

func (r *OrderRepo) Update(ctx context.Context, order *domain.Order) error {
	return update(ctx, r.db, order)
}

func (r *OrderRepo) CreateAuditLog(ctx context.Context, orderID, action, oldCustomerID, newCustomerID string) error {
	return createAuditLog(ctx, r.db, orderID, action, oldCustomerID, newCustomerID)
}

func (r *OrderRepo) WithTransaction(ctx context.Context, fn func(tx contracts.OrderRepository) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}

	if err := fn(&txRepo{tx: tx}); err != nil {
		_ = tx.Rollback()
		return err
	}

	return tx.Commit()
}

// --- txRepo implements contracts.OrderRepository ---

func (r *txRepo) Retrieve(ctx context.Context, orderID string) (*domain.Order, error) {
	return retrieve(ctx, r.tx, orderID)
}

func (r *txRepo) Update(ctx context.Context, order *domain.Order) error {
	return update(ctx, r.tx, order)
}

func (r *txRepo) CreateAuditLog(ctx context.Context, orderID, action, oldCustomerID, newCustomerID string) error {
	return createAuditLog(ctx, r.tx, orderID, action, oldCustomerID, newCustomerID)
}

func (r *txRepo) WithTransaction(_ context.Context, fn func(tx contracts.OrderRepository) error) error {
	// Already inside a transaction — execute directly (no nested transactions).
	return fn(r)
}

// --- shared query functions ---

func retrieve(ctx context.Context, q queryable, orderID string) (*domain.Order, error) {
	row := q.QueryRowContext(ctx,
		"SELECT id, customer_id, status, total_cents, created_at FROM orders WHERE id = $1",
		orderID,
	)

	var o domain.Order
	if err := row.Scan(&o.ID, &o.CustomerID, &o.Status, &o.TotalCents, &o.CreatedAt); err != nil {
		return nil, fmt.Errorf("scan order %s: %w", orderID, err)
	}
	return &o, nil
}

func update(ctx context.Context, q queryable, order *domain.Order) error {
	_, err := q.ExecContext(ctx,
		"UPDATE orders SET customer_id = $1, status = $2, total_cents = $3 WHERE id = $4",
		order.CustomerID, order.Status, order.TotalCents, order.ID,
	)
	return err
}

func createAuditLog(ctx context.Context, q queryable, orderID, action, oldCustomerID, newCustomerID string) error {
	_, err := q.ExecContext(ctx,
		"INSERT INTO audit_logs (order_id, action, old_customer_id, new_customer_id) VALUES ($1, $2, $3, $4)",
		orderID, action, oldCustomerID, newCustomerID,
	)
	return err
}
