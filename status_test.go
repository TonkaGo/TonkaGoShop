package tonkagoshop

import "testing"

func TestValidateOrderTransition(t *testing.T) {
	tests := []struct {
		name string
		from OrderStatus
		to   OrderStatus
		ok   bool
	}{
		{name: "open to paid", from: OrderOpen, to: OrderPaid, ok: true},
		{name: "paid to shipped", from: OrderPaid, to: OrderShipped, ok: true},
		{name: "open to shipped", from: OrderOpen, to: OrderShipped, ok: false},
		{name: "cancelled to paid", from: OrderCancelled, to: OrderPaid, ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateOrderTransition(tt.from, tt.to)
			if tt.ok && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !tt.ok && err == nil {
				t.Fatal("expected transition error")
			}
		})
	}
}
