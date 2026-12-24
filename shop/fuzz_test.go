package shop

import (
	"encoding/base64"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
)

func FuzzParseMinorUnits(f *testing.F) {
	for _, seed := range []string{"24.50", "24.5", "24.", "2450", "-0.50", "24.-5", "24.+5", "92233720368547759.00", ""} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		amount, err := parseMinorUnits(text)
		if err != nil {
			return
		}
		if amount < 0 || amount > maxMinorUnits {
			t.Fatalf("%q = %d is out of range", text, amount)
		}
		if back, err := parseMinorUnits(fmt.Sprintf("%d.%02d", amount/100, amount%100)); err != nil || back != amount {
			t.Fatalf("%q = %d came back as %d, %v", text, amount, back, err)
		}
	})
}

func TestNormalizeCartLinesBoundsQuantity(t *testing.T) {
	got := normalizeCartLines([]CartLine{
		{Product: "/ /tent", Quantity: maxCartQuantity}, {Product: "tent", Quantity: math.MaxInt},
	})
	if want := []CartLine{{Product: "tent", Quantity: maxCartQuantity}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// A signed cart may hold any JSON. An unsigned one never counts.
func FuzzDecodeCart(f *testing.F) {
	f.Setenv(cartEnv, strings.Repeat("s", 64))
	f.Add(`[{"product":"tent","quantity":2}]`)
	f.Add(`[{"product":"tent","quantity":99},{"product":"/tent","quantity":9223372036854775807}]`)
	f.Add(`{"product":1}`)
	f.Fuzz(func(t *testing.T, raw string) {
		if lines := DecodeCart(raw); lines != nil {
			t.Fatalf("unsigned cart accepted: %v", lines)
		}
		payload := base64.RawURLEncoding.EncodeToString([]byte(raw))
		lines := DecodeCart(payload + "." + signPayload(payload))
		if len(lines) > maxCartLines {
			t.Fatalf("%d lines", len(lines))
		}
		for _, line := range lines {
			if line.Product == "" || line.Quantity < 1 || line.Quantity > maxCartQuantity {
				t.Fatalf("invalid line %+v", line)
			}
		}
		if back := DecodeCart(EncodeCart(lines)); len(lines) > 0 && !reflect.DeepEqual(back, lines) {
			t.Fatalf("%v came back as %v", lines, back)
		}
	})
}

func FuzzDecodeConfirmPayload(f *testing.F) {
	f.Setenv(cartEnv, strings.Repeat("s", 64))
	f.Add(`{"order":1,"issued_at":4102444800}`)
	f.Add(`{"order":-1,"issued_at":1}`)
	f.Fuzz(func(t *testing.T, raw string) {
		if _, ok := decodeConfirmPayload(raw); ok {
			t.Fatal("unsigned link accepted")
		}
		payload := base64.RawURLEncoding.EncodeToString([]byte(raw))
		if got, ok := decodeConfirmPayload(payload + "." + signPayload("shop-confirm:"+payload)); ok && got.OrderID < 1 {
			t.Fatalf("invalid order %d", got.OrderID)
		}
	})
}
