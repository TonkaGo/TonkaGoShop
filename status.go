package tonkagoshop

import "fmt"

type OrderStatus string

const (
	OrderOpen      OrderStatus = "open"
	OrderPaid      OrderStatus = "paid"
	OrderShipped   OrderStatus = "shipped"
	OrderCancelled OrderStatus = "cancelled"
	OrderRefunded  OrderStatus = "refunded"
)

var allowedOrderTransitions = map[OrderStatus][]OrderStatus{
	OrderOpen:      {OrderPaid, OrderCancelled},
	OrderPaid:      {OrderShipped, OrderCancelled, OrderRefunded},
	OrderShipped:   {OrderRefunded},
	OrderCancelled: {},
	OrderRefunded:  {},
}

// ValidateOrderTransition checks a shop-defined status transition.
// Core object persistence remains the responsibility of the caller.
func ValidateOrderTransition(from, to OrderStatus) error {
	for _, allowed := range allowedOrderTransitions[from] {
		if allowed == to {
			return nil
		}
	}
	return fmt.Errorf("invalid order status transition: %s -> %s", from, to)
}
