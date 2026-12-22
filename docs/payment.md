# Connecting an online payment service

The shop has the payment methods `card` and `twint`, but no payment service of its
own. A service such as Payrexx, Datatrans or Stripe needs a contract and its own
keys, so your project connects it with a small Go type. Without one, the
checkout does not offer the two methods and **Shop > Payments** says so.

## How a payment runs

1. The customer orders. The order is stored with the status `open` and the payment
   state `pending`. Its pieces are reserved.
2. **Pay now** on the order page and in the mail opens the payment page of the service.
   The shop never sees card data.
3. The service sends the customer back to the order page and calls
   `/b/shop/payments/<key>`.
4. On both occasions the shop asks the service for the state. It compares amount and
   currency and sets the order to **Paid**.

| Case | Result |
|---|---|
| Payment failed or stopped | The order stays open, the customer can try again |
| Another amount or currency, or money for a cancelled order | The order is not changed. **Shop > Orders** shows **Check payment** |
| No payment within 24 hours | The order is cancelled, pieces and gift vouchers are returned |

Refund a payment in the administration of the service. Then set the order to **Refunded**.

## Write a gateway

```go
type gateway struct{ apiKey, webhookSecret string }

func (gateway) Key() string       { return "example" }
func (gateway) Methods() []string { return []string{shop.MethodCard, shop.MethodTWINT} }

// Start creates the payment and returns its id and payment page.
func (g gateway) Start(ctx context.Context, r shop.PaymentRequest) (shop.Payment, error)

// Payment reads the state from the service.
func (g gateway) Payment(ctx context.Context, id string) (shop.Payment, error)

// Notification checks the signature and returns the id of the payment.
func (g gateway) Notification(r *http.Request) (string, error)
```

Register it before the start:

```go
if err := shop.RegisterGateway(gateway{os.Getenv("EXAMPLE_API_KEY"), os.Getenv("EXAMPLE_WEBHOOK_SECRET")}); err != nil {
	log.Fatal(err)
}
```

## Rules

- Keep the keys in environment variables, never in the code.
- `Notification` must check the signature of the service with a constant-time
  comparison and return an error if it is wrong. Its body is not trusted for anything else.
- Pass `IdempotencyID` to the service. A second click then opens the same payment.
- Return amounts in minor units exactly as the service reports them. Do not copy them
  from the request.
- `Payment` returns `pending`, `paid` or `failed` and the id it was asked for.
- Each call has ten seconds.

Then add the method under **Shop > Payments** and test it with the test account of
the service: paid, stopped, failed and a notification with a wrong signature.
