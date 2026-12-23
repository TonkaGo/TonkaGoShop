---
sidebar_position: 1.1
title: What you can build
---

# What you can build with the shop

Every product has a type, and every rule can apply to all customers, to one
group or to one customer. These examples combine the two. All of them work with the
bundle as it is, unless the text says that a developer has to add something.

| You want to | Use | More |
|---|---|---|
| Sell goods in sizes or colours | Product type **kauf** with variants | [Products](products.md) |
| Rent out equipment | Product type **vermietung** | [Reservations](reservations.md) |
| Sell courses, guided walks or other services | Product type **leistung** | [Below](#courses-trips-and-services) |
| Sell gift vouchers | Product type **voucher** | [Gift vouchers](vouchers.md) |
| Offer trade prices | Customer group, discount and payment method | [Below](#prices-for-trade-customers) |
| Sell abroad | Countries, currencies and tax rates | [Below](#several-countries-and-currencies) |
| Keep a small shop simple | Switch off features | [Features on and off](features.md) |
| Sell from several branches | Stock, delivery area and pickup for each location | [Several locations](locations.md) |
| Let customers collect orders | Pickup and payment on pickup | [Shipping](shipping.md) |
| Place products in any page | Three bricks | [Below](#products-inside-your-pages) |
| Use your own design | Colours, bricks or templates | [Build your own layout](custom-layout.md) |
| Design the whole ordering process yourself | Own templates and template controllers | [Build the whole shop yourself](build-your-shop.md) |

The product types carry German keys in the product form: `kauf` is a sale,
`vermietung` a rental and `leistung` a service.

## Goods with variants

Create the product with its texts, pictures and price. Add one child object for each
size or colour. A variant takes over everything you leave empty, so it often needs
only its own title, stock or price. The product page offers the variants for selection,
the catalog shows the product once.

With the PIM bundle you create all combinations at once. See
[Create variants](https://tonkago.github.io/TonkaGoDocs/PIM/guide/#create-variants).

## Rental

Enter a daily price and, if you like, a weekly price. Visitors choose the period and send a
request. It blocks the period only after you have confirmed it.

## Courses, trips and services

A service is ordered like a product, but it has no shipping costs and cannot be returned
through the shop. Use the stock as the number of places: with a stock of 12, the
thirteenth place cannot be sold. Create one variant for each date, with its own stock.

There is no seat plan and no calendar for participants.

## Prices for trade customers

1. Open the customer and enter a group, for example `trade`.
2. Create a discount for the target **group** with the same name.
3. Create a payment method for this group, for example invoice, and leave prepayment for everybody.
4. Set `visible_target` on products that only this group may see.

Customers see their terms after signing in. Somebody who only types a known
email address gets an order with a warning, which disappears when the link in the mail
is used. Do not deliver before that.

A discount applies to all products. A price list for each customer is not included.

## Several countries and currencies

- A product, shipping method or payment method can be limited to certain countries.
- A shipping method can have its own price for each country.
- A currency needs an exchange rate. A fixed euro price in `price_eur` takes precedence.
- Each country has its own standard and reduced tax rate.
- Pages, products and mails follow the languages of the website.

The rates are not updated automatically. Clarify with your tax adviser which taxes apply abroad.

## Size of the shop

The product page, the cart and the checkout stay fast with many products. The catalog page reads all products
for its filters. On a developer machine it took about 0.1 seconds with 500 products and 1 second with 5,000.
Above that, plan a search service of your own.

## Products inside your pages

Editors place the bricks **shop-product-list**, **shop-add-to-cart** and **shop-cart** on any page.
A travel report can therefore end with the matching equipment.

## Your own design

The shop follows the colours of the website. You can also place products in any page, write your
own bricks or replace whole shop pages. [Build your own layout](custom-layout.md) shows each way with
a tested example.

## Online payment

The shop has the complete process for online payments, but no payment service. A
developer connects one with a contract of yours, as described in
[Payments](payments.md#online-payment).

## Not included

- a ready connection to a payment service
- credit notes and return labels
- QR-IBAN with a structured reference
- splitting one order between locations
- passwords for customer accounts, sign-in works by mail link
- several independent shops in one installation

[Shop overview](../README.md)
