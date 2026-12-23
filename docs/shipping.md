---
sidebar_position: 5
---

# Shipping

Open **Shop → Shipping**. Check the delivery name in each storefront
language, the destination countries, prices and active period. Keep
collection at the store distinct from postal delivery.

![Shipping methods with prices, countries and weight bands.](images/shipping.png)

## Weight bands

The field `weight_grid` holds the price for each weight. Prices are in the smallest unit:

```json
[
  {"max_weight_kg": 2, "price": 590},
  {"max_weight_kg": 10, "price": 1090}
]
```

An order of 1.5 kg costs 5.90, one of 6 kg costs 10.90. The weight of the products
decides, so enter it for each of them. A product without a weight counts as 0 kg.
The last price also applies to everything heavier, so add bands up to your heaviest parcel.

## Other rules

| Field | Effect |
|---|---|
| `price` | Price without a weight band |
| `country_prices` | Fixed price for a country, before the weight bands |
| `free_from` | Free delivery from this value of goods |
| `delivery_time` | Text for the customer, for example "2 to 3 days" |
| `pickup` | Collection without shipping costs |

With [several locations](locations.md), customers choose the branch for a pickup. An order to a country that
no shipping method reaches is refused.

## Check the result

Test one supported destination and one outside the delivery area. A Swiss
address and a foreign address are useful examples for a local shop.
Verify the delivery charge in the final order as well as in the cart.

[Shop overview](../README.md)
