package complete_order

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

func (uc *Interactor) Execute(ctx context.Context, orderID string) error {
	order, err := uc.repo.Retrieve(ctx, orderID)
	if err != nil {
		return fmt.Errorf("retrieve order %s: %w", orderID, err)
	}

	if err := order.Complete(); err != nil {
		return fmt.Errorf("complete order %s: %w", orderID, err)
	}

	if err := uc.repo.Update(ctx, order); err != nil {
		return fmt.Errorf("persist order %s: %w", orderID, err)
	}

	return nil
}
