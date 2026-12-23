---
sidebar_position: 5.1
title: Several locations
---

# Several locations

One shop can sell from several branches, also in different countries. Each location has its own
stock and delivery area. The shop decides which location carries out an order.

## Set up the locations

1. Open **Shop → Features**, switch on **Several locations** and save.
2. Open **Shop → Locations** and add your first branch. Mark it as **Main location**: it takes over the stock you already have.
3. Add the other branches with their address and delivery area.
4. Open **Shop → Products**, choose a number in the stock column and enter how much each location has. A new location starts with 0.

![Two locations. Zurich is its own company, Berlin sells the stock entered in the products.](images/locations.png)

| Field | Meaning |
|---|---|
| Delivery area | countries this location delivers to, for example `DE, AT`. Empty means all countries |
| Main location | sells the stock entered in the products. Choose one location and keep it |
| Pickup | customers can collect here |
| Opening hours | shown beside the pickup |
| Email for orders | gets a copy of each order mail of this location |
| Company, VAT number, IBAN | only for a branch that is its own company |
| Sort order | among equal locations, the lowest number comes first |

Without an active location the shop works as before, with one stock.

![The stock of each location in the product list.](images/stock-locations.png)

## How the shop chooses a location

1. Only locations that deliver to the country of the customer count.
2. A location that names the country comes before one that delivers everywhere.
3. The first of them that has all items gets the order.

Example with Berlin for `DE, AT` and Zurich for `CH`: an order to Vienna goes to Berlin. If Berlin
is sold out, the order is refused, even if Zurich still has the item, because Zurich does not deliver there.
Leave the delivery area of Zurich empty if it should step in.

The shop checks and books the stock in one step. When two customers order the last piece at the
same moment, one gets it and the other sees that it is sold out. A cancelled order returns its
pieces to its location.

The shipping methods and their prices apply to all locations. Limit a method to countries
if one branch uses another carrier. See [Shipping](shipping.md).

## Pickup

With an active shipping method for pickup, customers choose where they collect. Only locations
that have all items are offered. The tax of the country of the pickup applies.

![Customers choose between delivery and pickup at a location.](images/pickup-locations.png)

## Orders and invoices

**Shop → Orders** shows the location of each order and filters by it.

![Orders with their location and the filter for one location.](images/orders-locations.png)

Fill in the company of a location only if it is its own company. Its invoices then show its name, address, VAT
number and IBAN. All other invoices show the details under **Shop → Company**. Ask your
tax adviser which company sells in which country.

## In your own checkout

Each pickup in `.Controller.ShippingMethods` already stands for one location, so an own checkout works without
changes. Show this message as well. It tells the customer that no location has all items for the
chosen method:

```html
{{ with .Controller.Unavailable }}<p class="shop-note is-error">{{ . }}</p>{{ end }}
```

Place it inside the area `data-shop-part="methods"`, so it changes with the country.

## Limits

- One order goes to one location and is never split. If no location has everything, the customer is asked to order the items separately.
- You cannot move an order to another location. Cancel it and order again.
- All locations share one series of order numbers and the same prices.
- Everyone who manages the shop sees all locations.
- Rentals have no location.

[Shop overview](../README.md)
