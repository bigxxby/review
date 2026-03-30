package contracts

import (
	"context"

	"github.com/bigxxby/review/domain"
)

// OrderRepository defines the persistence contract for orders.
// Use cases depend on this interface, not on concrete implementations.
type OrderRepository interface {
	Retrieve(ctx context.Context, orderID string) (*domain.Order, error)
	Update(ctx context.Context, order *domain.Order) error
	CreateAuditLog(ctx context.Context, orderID, action, oldCustomerID, newCustomerID string) error

	// WithTransaction executes fn within a single database transaction.
	// If fn returns an error, the transaction is rolled back.
	WithTransaction(ctx context.Context, fn func(tx OrderRepository) error) error
}
