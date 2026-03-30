package domain

import (
	"fmt"
	"time"
)

type OrderStatus string

const (
	StatusPending   OrderStatus = "PENDING"
	StatusConfirmed OrderStatus = "CONFIRMED"
	StatusCompleted OrderStatus = "COMPLETED"
	StatusCancelled OrderStatus = "CANCELLED"
)

var (
	ErrInvalidStatusTransition = fmt.Errorf("invalid status transition")
)

type Order struct {
	ID         string
	CustomerID string
	Status     OrderStatus
	TotalCents int64
	CreatedAt  time.Time
}

// Complete validates the business rule and transitions the order to COMPLETED.
// Pure domain logic — no infrastructure dependencies.
func (o *Order) Complete() error {
	if o.Status != StatusConfirmed {
		return fmt.Errorf("%w: cannot complete order in status %q", ErrInvalidStatusTransition, o.Status)
	}

	o.Status = StatusCompleted
	return nil
}

// Transfer validates and changes order ownership.
func (o *Order) Transfer(newCustomerID string) (oldCustomerID string, err error) {
	if newCustomerID == "" {
		return "", fmt.Errorf("new customer ID must not be empty")
	}
	if o.CustomerID == newCustomerID {
		return "", fmt.Errorf("order already belongs to customer %q", newCustomerID)
	}

	oldCustomerID = o.CustomerID
	o.CustomerID = newCustomerID
	return oldCustomerID, nil
}
