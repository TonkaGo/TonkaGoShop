package shop

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strconv"

	"github.com/TonkaGo/TonkaGoCore/site"
)

var errOrderGone = errors.New("shop: the order no longer exists")

type afterUnlockKey struct{}

// afterUnlock collects work that hooks have to do once the lock is free.
type afterUnlock struct{ work []func() }

// runAfterUnlock runs work now, or when the lock of the order is released.
// The host calls hooks inside the change, and one instance holds only one
// shop lock at a time: a hook that locks would wait for itself.
func runAfterUnlock(ctx context.Context, work func()) {
	if later, ok := ctx.Value(afterUnlockKey{}).(*afterUnlock); ok {
		later.work = append(later.work, work)
		return
	}
	work()
}

// withOrder runs change while it holds the lock of the order. change must
// pass its context on and must not call other services.
func withOrder(ctx context.Context, objects site.ObjectReader, orderID int64, change func(context.Context, *site.Object) error) error {
	later := &afterUnlock{}
	err := func() error {
		unlock, err := lockStore(ctx, "order:"+strconv.FormatInt(orderID, 10))
		if err != nil {
			return err
		}
		defer unlock()
		order, err := storedObject(ctx, objects, orderID)
		if err != nil {
			return fmt.Errorf("load shop order: %w", err)
		}
		if order == nil || order.ClassKey != classOrder {
			return errOrderGone
		}
		return change(context.WithValue(ctx, afterUnlockKey{}, later), order)
	}()
	for _, work := range later.work {
		work()
	}
	return err
}

// changeOrder saves single fields of an order inside withOrder.
func (s *hostStore) changeOrder(ctx context.Context, order *site.Object, changes map[string]any) error {
	data := maps.Clone(order.Data)
	maps.Copy(data, changes)
	if err := s.host.UpdateObject(ctx, s.access, order.ID, data); err != nil {
		return fmt.Errorf("shop order %d: %w", order.ID, err)
	}
	order.Data = data
	return nil
}
