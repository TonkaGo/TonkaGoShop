---
sidebar_position: 1.5
title: Features on and off
---

# Switch features on and off

A small shop does not need gift vouchers, rental or five currencies. Open **Shop → Features**
and choose what your shop uses. A feature that is off disappears from the navigation, from the
tabs of the shop and from the website.

![The Features page of a small shop. The tabs show only what is switched on.](images/features.png)

**Small shop**, **Standard** and **Everything** fill in a selection. Change single features if you like, then choose **Save**.

| Feature | Small | Standard | Without it |
|---|---|---|---|
| Stock | on | on | every product can always be ordered |
| Shipping and pickup | on | on | the checkout has no shipping method; for services and downloads |
| Taxes | on | on | cart, order and invoice show no tax |
| Discounts | – | on | the regular prices apply, codes are refused |
| Gift vouchers | – | on | none are sold, and those already sold cannot be redeemed |
| Customer accounts | – | on | everyone orders as a guest, there are no wish lists or customer groups |
| Reviews | – | on | products show no ratings |
| Returns | – | on | the order page has no return form |
| Rental | – | on | rental products are hidden |
| Several currencies | – | on | only the currency of the shop applies |
| [Several locations](locations.md) | – | – | the shop has one stock |

## What happens to the data

Nothing is deleted. Customers, vouchers, reviews and all other entries stay and are back when you
switch the feature on again. After an update every feature that you had before is still on.

Before you switch off gift vouchers, check for open balances. Customers cannot
redeem them during that time.

The server applies the choice as well. The address of a page that is off answers with "not found",
and a form that somebody sends by hand is refused.

A change applies at once. With several servers it can take ten seconds until all of them
follow. The navigation in Studio follows the next time you open it.

## Who may change it

Everyone with the right **Manage shop** can switch features. The object behind it is
`shop_settings` in the folder `/shop-einstellungen`.

## In your own templates

Every shop page has the switches in `.Controller.Features`. Use them for parts that belong to a feature:

```html
{{ if .Controller.Features.reviews }}
  <h2>What customers say</h2>
{{ end }}
```

On a page whose feature is off, `.Controller.Off` is true and the other values are missing. Start
such a page with this check:

```html
{{ if .Controller.Off }}
  <p>This page is not available.</p>
{{ else }}
  …
{{ end }}
```

The keys are `stock`, `shipping`, `taxes`, `discounts`, `vouchers`, `customers`, `reviews`, `returns`,
`rental`, `currencies` and `locations`.

[Shop overview](../README.md)
