---
sidebar_position: 10
title: Connect a payment service
---

# Connecting an online payment service

The shop knows the online methods `card` and `twint`, and a payment service can bring
any others, such as PayPal, iDEAL, Bancontact or a bank debit. It has no service of its own.
A service such as Mollie, Adyen, Stripe, Payrexx or Datatrans needs a contract and its own
keys, so your project connects it with a small Go type. Without one, the
checkout does not offer online methods and **Shop > Payments** says so.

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
| No payment within 24 hours (`TONKAGO_SHOP_PAYMENT_HOURS`) | The order is cancelled, pieces and gift vouchers are returned |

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

## Other methods and countries

`Methods` can return keys of your own. They may contain lower-case letters, digits and `-`, but not
the names of the built-in methods `invoice`, `prepay`, `installment` and `pickup`. `MethodLabel` is
optional and names them for the checkout:

```go
func (gateway) Methods() []string { return []string{shop.MethodCard, "ideal", "bancontact"} }

func (gateway) MethodLabel(method string) string {
	return map[string]string{"ideal": "iDEAL", "bancontact": "Bancontact"}[method]
}
```

After the next start the methods appear under **Shop > Payments** as a provider. Enter the countries
there in which a method applies, for example only `NL` for iDEAL. `Start` receives the chosen method
in `Method` and the delivery country in `Country`.

You can register several gateways, for example one for each country. If two offer the
same method, the first one carries it out.

A bank debit can take days until the money has arrived. Set `TONKAGO_SHOP_PAYMENT_HOURS` to a time
that is long enough, for example `168` for seven days. The pieces stay reserved until then. While
`Payment` returns `pending`, it must also return the `URL` of its page, otherwise **Pay now** shows an error.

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

[Shop overview](../README.md)
