package bulk_complete

import (
	"context"
	"fmt"

	"github.com/bigxxby/review/contracts"
	"golang.org/x/sync/errgroup"
)

const maxConcurrency = 10

type Interactor struct {
	repo contracts.OrderRepository
}

func NewInteractor(repo contracts.OrderRepository) *Interactor {
	return &Interactor{repo: repo}
}

func (uc *Interactor) Execute(ctx context.Context, orderIDs []string) error {
	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(maxConcurrency)

	for _, id := range orderIDs {
		orderID := id
		g.Go(func() error {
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
		})
	}

	return g.Wait()
}
