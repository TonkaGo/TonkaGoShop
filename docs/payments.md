---
sidebar_position: 8
---

# Payments and currencies

Open **Shop → Payments**. Check the display name, active state and
eligible customer group. Customers can choose invoice, prepayment, payment
on pickup or instalments. An active entry applies as soon as you save it.

![Payment methods. Without a payment service, only offline methods are available.](images/payments.png)

| Method | Note |
|---|---|
| **Invoice** | with the Swiss QR payment part when the company has an IBAN |
| **Prepayment** | deliver after the payment has arrived |
| **Payment on pickup** | offered only together with a pickup |
| **Instalments** | three monthly payments that you check yourself |

## Online payment

Card, TWINT, PayPal, iDEAL, Bancontact and other online methods need a contract with a
payment service. A developer first
[connects the service](payment-gateway.md) in your project.
The shop itself stays unchanged. Until then, the page says **No payment service is connected**
and the checkout does not offer online methods.

Afterwards, choose **Add payment method** and select the method under **Provider**. Enter the
countries in which it applies, for example `NL` for iDEAL. Leave the field empty for all countries.

Orders without a payment are cancelled after 24 hours. A bank debit can take
longer: `TONKAGO_SHOP_PAYMENT_HOURS` sets another time, up to 720 hours.

## Country and currency of the shop

The shop starts with Switzerland and CHF. For another country, a developer sets two values
in the server environment **before** the setup, for example for a shop in the Netherlands:

```bash
TONKAGO_SHOP_COUNTRY=NL
TONKAGO_SHOP_CURRENCY=EUR
```

The setup then creates shipping in this currency. The field **Price** of a product is
in this currency too. For AT, BE, DE, ES, FR, GB, IT, LU and NL it also creates the standard tax rate. In other
countries, add the rate under **Taxes**. A shop that is already installed keeps its tax and shipping entries. Change them in Studio.

Amounts always have two decimals, so currencies such as JPY are not supported.

## Currencies

Under **Currencies**, verify the source and destination currencies and the
exchange rate. Use a simple price to check the conversion direction.
Compare the displayed amount with the saved order before you open the shop.

## Taxes

Under **Taxes**, check the standard rate for each country and add the reduced rates that you need.
The cart, order, email and invoice show the tax included in the price.

[Shop overview](../README.md)
