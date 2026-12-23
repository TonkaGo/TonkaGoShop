---
sidebar_position: 3
---

# Orders

Open **Shop → Orders** and expand the test order. Compare each line with
the cart, including the quantity, price, discount and shipping. Confirm
that the payment has arrived before marking an order as paid.

![Orders with number, customer, status and total.](images/orders.png)

Check the delivery address and tracking details before changing the order
status.

![An order opened for editing with status and tracking number.](images/order-edit.png)

Paid, shipped, cancelled and refunded orders inform the customer by
email. Use test data and a local mail sink when rehearsing the workflow.
Cancelling or refunding an order returns the items to stock and the amount of
a used gift voucher to its balance. See also [Reservations](reservations.md).

**Check payment** marks an order whose online payment does not match, for example
because of another amount. Compare it with the payment service first.

A shop with [several locations](locations.md) shows the location of each order and filters by it.

## Before you process orders

- **Customer terms wait for confirmation.** Anyone can type an e-mail address. An
  order with a price, payment method or product that is meant for one customer
  or group only therefore carries a warning in the payment note
  (`ATTENTION, customer terms …`, in the language of the order). Carry it out only
  after the customer used the link in the mail; the warning then disappears.
- **A status change sends a mail.** Paid, shipped, cancelled and refunded orders
  inform the customer. Unpublish the status mail to stop that.
- **Reservation requests do not block the period.** Only the status
  **Confirmed** does. Check the requests in the administration.
- **A return does not refund anything.** Set the order to **Refunded** when you pay the
  money back. The pieces and a used gift voucher are then booked back.
- **Gift vouchers are like cash.** The codes are sent as soon as the order is paid. If
  you cancel that order, its codes stop working, even if part of the balance is used.
- **Unpaid online orders are cancelled after 24 hours.** `TONKAGO_SHOP_PAYMENT_HOURS` changes the time. This needs `serve` to run its
  scheduled jobs.
- **Reviews wait for you.** They appear when you publish them.
- **At most five mails per recipient and hour.** The order or reservation is still
  stored when a mail is skipped.

## Invoice

The order email carries the invoice as PDF when **Shop → Company** has an address.
With a Swiss IBAN, invoices in CHF and EUR include the QR payment part. Enter the
normal IBAN of the account. A QR-IBAN is not supported.

## Returns

Customers request a return on the page of their order, within 30 days unless the
administrator sets another period. They open it with the link in the email.
Under **Shop → Returns**, choose the next status and add a message.
Each new status is sent to the customer. A return does not refund money: pay it
back, then set the order to **Refunded**.

![Return requests with order, reason and status.](images/returns.png)

[Shop overview](../README.md)
