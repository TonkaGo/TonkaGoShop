---
sidebar_position: 2
---

# Products

Open **Shop → Products**. Find the product by name or path. Check its price,
currency, publication status and references. Compare the listing with the
storefront in the same language.

![Products with price, stock and publication status.](images/products.png)

For a test, use a walking map priced at CHF 12. Put two copies in the cart.
The subtotal should be CHF 24 before delivery and discounts. If the product
is missing, check its publication.

A product with a stock value cannot be sold below zero. With stock 0 it is
shown as sold out. Leave the field empty if you do not count the stock.
Choose the number in the stock column to correct it. With [several locations](locations.md),
the dialog lists all of them.
Variants such as sizes are child objects. They take over the values of the product
that you leave empty, including the stock.

## Fields that change the offer

| Field | Effect |
|---|---|
| `product_type` | `kauf` sale, `vermietung` rental, `leistung` service, `voucher` gift voucher |
| `price` | Price in the smallest unit: `2450` is 24.50 |
| `price_eur` | Fixed price in euros instead of the converted one |
| `price_day`, `price_week` | Rental prices |
| `weight` | Weight in kilograms for the shipping costs |
| `countries` | Only visitors from these countries see the product |
| `visible_target` | `all`, one `customer` or one `group` |
| `tax_category` | `standard`, `reduced` or `zero` |
| `related` | Products to suggest on the product page |

## Reviews

Signed-in customers can rate a product once, after the order is paid or shipped.
New reviews wait under **Shop → Reviews** until you publish them.

![Reviews with rating, text and publication status.](images/reviews.png)

[Shop overview](../README.md)
