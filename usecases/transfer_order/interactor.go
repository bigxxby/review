package transfer_order

import (
	"context"
	"fmt"

	"github.com/bigxxby/review/contracts"
)

type Interactor struct {
	repo contracts.OrderRepository
}

func NewInteractor(repo contracts.OrderRepository) *Interactor {
	return &Interactor{repo: repo}
}

func (uc *Interactor) Execute(ctx context.Context, orderID, newCustomerID string) error {
	order, err := uc.repo.Retrieve(ctx, orderID)
	if err != nil {
		return fmt.Errorf("retrieve order %s: %w", orderID, err)
	}

	oldCustomerID, err := order.Transfer(newCustomerID)
	if err != nil {
		return fmt.Errorf("transfer order %s: %w", orderID, err)
	}

	// Execute Update and AuditLog atomically in a single transaction.
	// If any step fails, the entire transaction rolls back.
	err = uc.repo.WithTransaction(ctx, func(tx contracts.OrderRepository) error {
		if err := tx.Update(ctx, order); err != nil {
			return fmt.Errorf("update order: %w", err)
		}
		if err := tx.CreateAuditLog(ctx, orderID, "TRANSFERRED", oldCustomerID, newCustomerID); err != nil {
			return fmt.Errorf("create audit log: %w", err)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("transfer transaction for order %s: %w", orderID, err)
	}

	return nil
}
