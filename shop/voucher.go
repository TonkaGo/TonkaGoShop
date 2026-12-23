package shop

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/site"
)

// A gift voucher is a means of payment, not a discount: tax and shipping
// stay as they are, the balance lowers the amount due. Buying a product of
// the type "voucher" issues one per piece as soon as the order is paid.
const (
	classVoucher  = "shop_voucher"
	voucherFolder = "/shop-gutscheine"
	typeVoucher   = "voucher"

	// Without the characters that look alike; 32^16 codes are too many to
	// guess.
	voucherAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	voucherLength   = 16
)

const (
	voucherInvalid = "This gift voucher is not valid."
	voucherUsed    = "The balance of this gift voucher has changed. Please check your order and send it again."
)

// NewVoucherCode draws a code nobody can guess.
func NewVoucherCode() string {
	raw := make([]byte, voucherLength)
	_, _ = rand.Read(raw) // never fails
	for i, value := range raw {
		raw[i] = voucherAlphabet[int(value)%len(voucherAlphabet)]
	}
	return formatVoucher(string(raw))
}

// formatVoucher writes a code the way it is stored: ABCD-EFGH-JKLM-NPQR.
func formatVoucher(text string) string {
	code := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' {
			return r
		}
		return -1
	}, strings.ToUpper(text))
	if len(code) > 40 {
		return ""
	}
	return strings.ReplaceAll(spaced(code, 4, false), " ", "-")
}

// usableVoucher returns the voucher of a code with its balance, nil when it
// cannot pay in the currency today.
func usableVoucher(ctx context.Context, objects site.ObjectReader, text, currency string) (voucher *site.Object, balance int64, err error) {
	code := formatVoucher(text)
	if code == "" || !FeatureEnabled(FeatureVouchers) {
		return nil, 0, nil
	}
	found, err := storedObjects(ctx, objects, classVoucher, "code", code)
	if err != nil {
		return nil, 0, fmt.Errorf("find gift voucher: %w", err)
	}
	for i := range found {
		data := found[i].Data
		balance, _ := wholeField(data, "balance")
		until := dayOf(stringField(data, "valid_to", ""))
		if boolField(data, "active", false) && balance > 0 && strings.EqualFold(stringField(data, "currency", ""), currency) && (until == "" || until >= currentDay()) {
			return &found[i], balance, nil
		}
	}
	return nil, 0, nil
}

// spendVoucher takes up to total from the balance. The returned function
// gives it back when the order cannot be stored.
func spendVoucher(ctx context.Context, objects site.ObjectReader, text, currency string, total int64) (code string, amount int64, undo func(), err error) {
	store, ok := currentStore().(*hostStore)
	if !ok {
		return "", 0, nil, errors.New("shop: the bundle is not registered")
	}
	code = formatVoucher(text)
	unlock, err := store.Lock(ctx, "voucher:"+code)
	if err != nil {
		return "", 0, nil, err
	}
	defer unlock()
	voucher, balance, err := usableVoucher(ctx, objects, code, currency)
	if err != nil || voucher == nil {
		return "", 0, nil, err
	}
	amount = min(balance, total)
	if err := store.setBalance(ctx, voucher, balance-amount); err != nil {
		return "", 0, nil, err
	}
	return code, amount, func() { _ = store.refundVoucher(context.WithoutCancel(ctx), code, amount) }, nil
}

func (s *hostStore) setBalance(ctx context.Context, voucher *site.Object, balance int64) error {
	data := maps.Clone(voucher.Data)
	data["balance"] = strconv.FormatInt(balance, 10)
	if err := s.host.UpdateObject(ctx, s.access, voucher.ID, data); err != nil {
		return fmt.Errorf("gift voucher balance: %w", err)
	}
	return nil
}

func (s *hostStore) refundVoucher(ctx context.Context, code string, amount int64) error {
	unlock, err := s.Lock(ctx, "voucher:"+code)
	if err != nil {
		return err
	}
	defer unlock()
	found, err := s.Find(ctx, classVoucher, "code", code)
	if err != nil || len(found) == 0 {
		return err
	}
	balance, _ := wholeField(found[0].Data, "balance")
	return s.setBalance(ctx, &found[0], balance+amount)
}

// IssuedVoucher is a bought voucher for the mail and the order page.
type IssuedVoucher struct{ Code, Amount, ValidTo string }

func (s *hostStore) vouchersOf(ctx context.Context, orderID int64) ([]site.Object, error) {
	return s.Find(ctx, classVoucher, "order", strconv.FormatInt(orderID, 10))
}

func viewVouchers(objects []site.Object) []IssuedVoucher {
	list := make([]IssuedVoucher, 0, len(objects))
	for _, object := range objects {
		if !boolField(object.Data, "active", false) {
			continue
		}
		amount, _ := wholeField(object.Data, "amount")
		list = append(list, IssuedVoucher{
			Code: stringField(object.Data, "code", ""), ValidTo: dayOf(stringField(object.Data, "valid_to", "")),
			Amount: Price{Amount: amount, Currency: stringField(object.Data, "currency", "")}.String(),
		})
	}
	return list
}

// issueVouchers creates the vouchers of a paid order, once.
func (s *hostStore) issueVouchers(ctx context.Context, order *site.Object) ([]IssuedVoucher, error) {
	values := []int64{}
	for _, item := range orderItems(order.Data) {
		for range item.Quantity {
			if item.Type == typeVoucher && item.UnitPrice > 0 {
				values = append(values, item.UnitPrice)
			}
		}
	}
	if len(values) == 0 {
		return nil, nil
	}
	unlock, err := s.Lock(ctx, "vouchers-of:"+strconv.FormatInt(order.ID, 10))
	if err != nil {
		return nil, err
	}
	defer unlock()
	known, err := s.vouchersOf(ctx, order.ID)
	if err != nil {
		return nil, err
	}
	folder, err := s.host.EnsureFolder(ctx, s.access, voucherFolder)
	if err != nil {
		return nil, err
	}
	for _, value := range values[min(len(known), len(values)):] {
		amount := strconv.FormatInt(value, 10)
		code := NewVoucherCode()
		data := map[string]any{
			"code": code, "amount": amount, "balance": amount, "active": true, "order": strconv.FormatInt(order.ID, 10),
			"currency": stringField(order.Data, "currency", defaultShopCurrency()), "issued": currentDay(),
		}
		// The key appears in lists and addresses, so it does not hold the code.
		key := fmt.Sprintf("gutschein-%d-%d", order.ID, len(known)+1)
		created, err := s.host.CreateObject(ctx, s.access, bundle.NewObject{ParentID: &folder, Key: key, ClassKey: classVoucher, Data: data})
		if err != nil {
			return nil, fmt.Errorf("issue gift voucher: %w", err)
		}
		known = append(known, site.Object{ID: created.ID, ClassKey: classVoucher, Data: data})
	}
	return viewVouchers(known), nil
}

// blockVouchers stops the vouchers of a cancelled or refunded order.
func (s *hostStore) blockVouchers(ctx context.Context, orderID int64) error {
	known, err := s.vouchersOf(ctx, orderID)
	for _, voucher := range known {
		data := maps.Clone(voucher.Data)
		data["active"] = false
		err = errors.Join(err, s.host.UpdateObject(ctx, s.access, voucher.ID, data))
	}
	return err
}
