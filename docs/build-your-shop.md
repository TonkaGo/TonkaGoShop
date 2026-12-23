---
sidebar_position: 1.4
title: Build the whole shop yourself
---

# Build the whole shop yourself

You can write every shop page from scratch, from the product to the order. The bundle then
only supplies the data and carries out the order. This guide builds a complete ordering process
with its own markup, a checkout in three steps, an extra field and an extra layout.

All files on this page belong together and were tested with real orders in the demo shop. Copy
them as a starting point.

![The finished product page of this guide.](images/own-product.png)

## How template and controller work together

Each shop page consists of two parts that you can replace separately.

| Part | Does | Where you change it |
|---|---|---|
| **Template** | the HTML of the page and its forms | `templates/site/documents/shop-….html` in your project |
| **Template controller** | loads the data for the page and carries out its forms | Go code in your project |

A file or a controller of your project always takes precedence over the one of the bundle. What
you do not replace keeps working.

| Page | Template | Data and forms |
|---|---|---|
| Catalog | `shop-catalog.html` | products, categories, search |
| Product | `shop-product.html` | product, price, variants, adding to the cart, reviews, wish list |
| Cart | `shop-cart.html` | positions, quantities, discount code |
| Checkout | `shop-checkout.html` | addresses, shipping, payment, gift voucher, order |
| Order | `shop-confirm.html` | confirmation, payment, invoice, return |
| Account | `shop-account.html` | sign-in, orders, details |
| Rental | `shop-rental.html` | calendar and reservation |
| Invoice | `shop-invoice.html` | invoice as a web page |

In a template you find the data of the controller under `.Controller` and the state of the form
under `.Form`. For most shops the templates are enough. You need a
[controller](#extend-the-template-controller) only for your own data, checks or fields.

## Rules for every form

You are free in the markup, the order of the fields, the classes and the scripts. The server
relies on these points:

1. Send the form with `method="post"` to the same page.
2. Put `<input type="hidden" name="_csrf" value="{{ .Form.Token }}">` into every form.
3. Pass on the signed cart in the field `cart`. It holds products and quantities.
4. Keep the field names and the values of `action`.
5. Show `.Form.Errors` next to the fields and fill in `.Form.Values` again after an error.
6. Disable the buttons when `.Form.Preview` is set, so that nobody orders from the preview in Studio.

The server calculates prices, discounts, tax, shipping and stock again for every order. A changed
template or a manipulated form cannot change them.

The script `/b/shop/shop.js` is optional but useful. It keeps the cart between the pages and
updates the shipping costs. It looks for `data-shop-…` attributes and does not care about
your classes.

| Attribute | On | Effect |
|---|---|---|
| `data-shop-state`, `data-shop-pieces` | an element of the cart page | remembers the cart in the browser |
| `data-shop-token` | the field `cart` of the product form | adds to the remembered cart |
| `data-shop-cart` | links to the cart | opens the remembered cart |
| `data-shop-count` | an element inside such a link | shows the number of pieces |
| `data-shop-checkout` | the form of the checkout | updates the amounts after an error |
| `data-shop-refresh` | country, shipping and payment | loads the new amounts after a change |
| `data-shop-part="methods"`, `data-shop-part="summary"` | the areas that change with it | replaced with the new content |
| `data-shop-countries` | a select with countries | shows names instead of codes |
| `data-shop-ordered` | an element of the order page | empties the remembered cart |

## Create the product page

`templates/site/documents/shop-product.html`

```html
{{ define "content" }}
<link rel="stylesheet" href="/static/my-shop.css">
<script src="/b/shop/shop.js" defer></script>
{{ with .Controller.Product }}
{{ $shop := $.Controller }}{{ $text := $.Doc.Translation }}
<article class="my-product">
  <div class="my-stage">
    {{ range $i, $image := $shop.Images }}<img src="{{ $image }}" alt="{{ if eq $i 0 }}{{ $.Controller.Product.Data.title }}{{ end }}"{{ if $i }} loading="lazy"{{ end }}>{{ end }}
  </div>
  <div class="my-panel">
    <a href="{{ $shop.Links.Catalog }}">← {{ $text.Translate "Back to the catalog" "shop" }}</a>
    <h1>{{ or .Data.title .Key }}</h1>
    <p>{{ .Data.teaser }}</p>
    <p class="my-price">{{ $shop.Price.Format }} {{ with $shop.Price.Before }}<s>{{ . }}</s>{{ end }}</p>
    {{ range $shop.TaxLines }}<p class="my-small">{{ $text.Translate "incl. {rate} % VAT" "shop" (dict "rate" .Rate) }}</p>{{ end }}
    {{ with $.Form.Flash }}<p class="my-note" role="status">{{ . }}</p>{{ end }}

    {{ if $shop.Rental }}
      <a class="my-button" href="{{ $shop.Links.Rental }}?product={{ .Key }}">{{ $text.Translate "Check availability and reserve" "shop" }}</a>
    {{ else if $shop.SoldOut }}
      <p class="my-note">{{ $text.Translate "Sold out" "shop" }}</p>
    {{ else }}
      <form method="post">
        <input type="hidden" name="_csrf" value="{{ $.Form.Token }}">
        <input type="hidden" name="cart" value="{{ $.Form.Values.Get "cart" }}" data-shop-token>
        {{ if $shop.Choices }}
          <fieldset class="my-choices">
            <legend>{{ $text.Translate "Variant" "shop" }}</legend>
            {{ range $shop.Choices }}
            <label><input type="radio" name="product" value="{{ .Slug }}" required{{ if .SoldOut }} disabled{{ end }}><span>{{ .Title }}{{ with .Format }}<small>{{ . }}</small>{{ end }}</span></label>
            {{ end }}
          </fieldset>
        {{ else }}
          <input type="hidden" name="product" value="{{ $shop.Slug }}">
        {{ end }}
        <label class="my-field">{{ $text.Translate "Quantity" "shop" }}
          <input type="number" name="quantity" value="1" min="1" max="{{ if $shop.Limited }}{{ min $shop.Available 99 }}{{ else }}99{{ end }}" required>
        </label>
        {{ with index $.Form.Errors "product" }}<p class="my-error" role="alert">{{ . }}</p>{{ end }}
        <button type="submit" class="my-button"{{ if $.Form.Preview }} disabled{{ end }}>{{ $text.Translate "Add to cart" "shop" }}</button>
      </form>
    {{ end }}
    {{ with .Data.description }}<p class="my-lines">{{ . }}</p>{{ end }}
  </div>
</article>
{{ else }}
<h1>{{ .Doc.Translation.Translate "Product not found." "shop" }}</h1>
<p><a href="{{ .Controller.Links.Catalog }}">{{ .Doc.Translation.Translate "Back to the catalog" "shop" }}</a></p>
{{ end }}
{{ end }}
```

A product with variants sends the key of the chosen variant in `product`. After the form has been
sent, the visitor is on the cart page.

Reviews, the wish list, related products and quantity discounts are also in `.Controller`. Take their
forms from the
[template of the bundle](../templates/site/documents/shop-product.html)
if you want them.

## Create the cart

`templates/site/documents/shop-cart.html`

```html
{{ define "content" }}
<link rel="stylesheet" href="/static/my-shop.css">
<script src="/b/shop/shop.js" defer></script>
{{ $shop := .Controller }}{{ $text := .Doc.Translation }}
<section class="my-shop" data-shop-state="{{ $shop.State }}" data-shop-pieces="{{ $shop.Cart.Count }}">
  <h1>{{ $text.Translate "Cart" "shop" }}</h1>
  {{ with .Form.Flash }}<p class="my-note" role="status">{{ . }}</p>{{ end }}
  {{ if $shop.Missing }}<p class="my-note">{{ $text.Translate "No longer available:" "shop" }} {{ range $shop.Missing }}{{ . }} {{ end }}</p>{{ end }}

  {{ if $shop.Cart.Empty }}
    <p>{{ $text.Translate "Your cart is empty." "shop" }}</p>
    <a class="my-button" href="{{ $shop.Links.Catalog }}">{{ $text.Translate "Go to the catalog" "shop" }}</a>
  {{ else }}
    {{ with $shop.FreeShippingMissing }}<p class="my-note">Only {{ . }} more for free shipping.</p>{{ end }}
    {{ range $shop.Cart.Positions }}
    <form method="post" class="my-position">
      <input type="hidden" name="_csrf" value="{{ $.Form.Token }}">
      <input type="hidden" name="cart" value="{{ $shop.Cart.Token }}">
      <input type="hidden" name="code" value="{{ $shop.Code }}">
      <input type="hidden" name="product" value="{{ .Product }}">
      {{ if .Image }}<img src="{{ .Image }}" alt="">{{ else }}<span></span>{{ end }}
      <div><strong>{{ .Title }}</strong><br>{{ .PriceFormat }} {{ with .Discounts }}<em>{{ . }}</em>{{ end }}
        {{ if .Short }}<p class="my-error">{{ $text.Translate "Only {count} left" "shop" (dict "count" .Available) }}</p>{{ end }}</div>
      <label class="my-field">{{ $text.Translate "Quantity" "shop" }}
        <input type="number" name="quantity" min="0" max="99" value="{{ .Quantity }}" data-shop-submit></label>
      <strong>{{ .LineFormat }}</strong>
      <span>
        <button type="submit" name="action" value="update"{{ if $.Form.Preview }} disabled{{ end }}>{{ $text.Translate "Update" "shop" }}</button>
        <button type="submit" name="action" value="remove" formnovalidate{{ if $.Form.Preview }} disabled{{ end }}>{{ $text.Translate "Remove" "shop" }}</button>
      </span>
    </form>
    {{ end }}

    <div class="my-end">
      <form method="post">
        <input type="hidden" name="_csrf" value="{{ .Form.Token }}">
        <input type="hidden" name="cart" value="{{ $shop.Cart.Token }}">
        <label class="my-field">{{ $text.Translate "Discount code" "shop" }}
          <input name="code" maxlength="50" autocomplete="off" value="{{ $shop.Code }}"></label>
        <button type="submit" name="action" value="code"{{ if .Form.Preview }} disabled{{ end }}>{{ $text.Translate "Redeem" "shop" }}</button>
      </form>
      <div>
        <p class="my-price">{{ $text.Translate "Subtotal" "shop" }} {{ $shop.Cart.TotalFormat }}</p>
        <a class="my-button" href="{{ $shop.CheckoutURL }}">{{ $text.Translate "Go to checkout" "shop" }}</a>
      </div>
    </div>
  {{ end }}
</section>
{{ end }}
```

![The cart with its own rows and the note about free shipping.](images/own-cart.png)

Always link to the checkout with `.Controller.CheckoutURL`, because this address carries the cart.
The note about free shipping comes from the [controller below](#extend-the-template-controller). Without it
the note does not appear.

## Create the checkout in steps

The checkout is one page with one form. The steps are areas of this form that a small script
shows one after the other. Everything is sent together with the last button, so no half-finished
order can arise. Without JavaScript the visitor sees all steps below each other and can still order.

`templates/site/documents/shop-checkout.html`

```html
{{ define "content" }}
<link rel="stylesheet" href="/static/my-shop.css">
<script src="/b/shop/shop.js" defer></script>
<script src="/static/my-shop.js" defer></script>
{{ $shop := .Controller }}{{ $text := .Doc.Translation }}{{ $form := .Form }}
<section class="my-shop">
  <h1>{{ $text.Translate "Checkout" "shop" }}</h1>
  {{ if $shop.Cart.Empty }}
    <p>{{ $text.Translate "Your cart is empty." "shop" }}</p>
    <a class="my-button" href="{{ $shop.Links.Catalog }}">{{ $text.Translate "Go to the catalog" "shop" }}</a>
  {{ else }}
  {{/* Values of a signed-in customer, but never over what was typed. */}}
  {{ $fill := $shop.Fill }}{{ if $form.Errors }}{{ $fill = $shop.NoFill }}{{ end }}
  {{ $country := or ($form.Values.Get "country") $shop.Country }}
  {{ $total := or (index $form.Errors "expected_total") $shop.TotalAmount }}
  {{ with $form.Flash }}<p class="my-note" role="status">{{ . }}</p>{{ end }}
  {{ if and $form.Errors (not (index $form.Errors "voucher_ok")) }}
    <p class="my-error is-error" role="alert">{{ or (index $form.Errors "total") ($text.Translate "Please check the marked fields." "shop") }} {{ index $form.Errors "product" }}</p>
  {{ end }}

  <form method="post" data-shop-checkout data-my-steps>
    <input type="hidden" name="_csrf" value="{{ $form.Token }}">
    <input type="hidden" name="cart" value="{{ $shop.Cart.Token }}">
    <input type="hidden" name="code" value="{{ $shop.Code }}">
    <input type="hidden" name="currency" value="{{ $shop.Currency }}">
    <input type="hidden" name="terms_required" value="1">

    <section data-step>
      <h2 tabindex="-1">1. {{ $text.Translate "Delivery address" "shop" }}</h2>
      {{ template "my-field" (dict "Form" $form "Fill" $fill "Name" "name" "Type" "text" "Label" ($text.Translate "Name" "shop") "Required" true "Auto" "name") }}
      {{ template "my-field" (dict "Form" $form "Fill" $fill "Name" "email" "Type" "email" "Label" ($text.Translate "Email" "shop") "Required" true "Auto" "email") }}
      <div class="my-row">
        {{ template "my-field" (dict "Form" $form "Fill" $fill "Name" "address_street" "Type" "text" "Label" ($text.Translate "Street" "shop") "Required" true "Auto" "address-line1") }}
        {{ template "my-field" (dict "Form" $form "Fill" $fill "Name" "address_house_number" "Type" "text" "Label" ($text.Translate "Number" "shop") "Required" false "Auto" "off") }}
      </div>
      <div class="my-row">
        {{ template "my-field" (dict "Form" $form "Fill" $fill "Name" "address_zip" "Type" "text" "Label" ($text.Translate "Postal code" "shop") "Required" true "Auto" "postal-code") }}
        {{ template "my-field" (dict "Form" $form "Fill" $fill "Name" "address_city" "Type" "text" "Label" ($text.Translate "City" "shop") "Required" true "Auto" "address-level2") }}
      </div>
      <label class="my-field">{{ $text.Translate "Country" "shop" }}
        <select name="country" required data-shop-refresh data-shop-countries>
          {{ range $shop.Countries }}<option value="{{ . }}"{{ if eq . $country }} selected{{ end }}>{{ . }}</option>{{ end }}
        </select></label>
      {{ range $name := slice "country" "address" }}{{ with index $form.Errors $name }}<p class="shop-error my-error">{{ . }}</p>{{ end }}{{ end }}
      <button type="button" class="my-button" data-go="1" hidden>Continue to delivery</button>
    </section>

    <section data-step>
      <h2 tabindex="-1">2. {{ $text.Translate "Shipping method" "shop" }}</h2>
      <div data-shop-part="methods">
        {{ range $shop.ShippingMethods }}
        <label class="my-option"><input type="radio" name="shipping" value="{{ .Key }}" data-shop-refresh{{ if eq .Key $shop.Shipping.Key }} checked{{ end }}>
          <span><strong>{{ .Title }}</strong><br>{{ .Delivery }}</span><b>{{ if eq .Fee 0 }}{{ $text.Translate "free" "shop" }}{{ else }}{{ .FeeFormat }}{{ end }}</b></label>
        {{ else }}{{ if $shop.Cart.NeedsShipping }}<p class="my-error">{{ $text.Translate "We do not deliver to this country." "shop" }}</p>{{ end }}{{ end }}
        {{ with index $form.Errors "shipping" }}<p class="shop-error my-error">{{ . }}</p>{{ end }}
        <h3>{{ $text.Translate "Payment" "shop" }}</h3>
        {{ range $shop.PaymentMethods }}
        <label class="my-option"><input type="radio" name="payment" value="{{ .Key }}" data-shop-refresh{{ if eq .Key $shop.Payment.Key }} checked{{ end }}>
          <span><strong>{{ .Label }}</strong></span></label>
        {{ end }}
        {{ with index $form.Errors "payment" }}<p class="shop-error my-error">{{ . }}</p>{{ end }}
      </div>
      {{/* This field does not belong to the shop. The controller below handles it. */}}
      <label class="my-field">Preferred delivery day
        <select name="delivery_day">
          <option value="">Any day</option>
          {{ range slice "Tuesday" "Thursday" "Saturday" }}<option{{ if eq . ($form.Values.Get "delivery_day") }} selected{{ end }}>{{ . }}</option>{{ end }}
        </select></label>
      {{ with index $form.Errors "delivery_day" }}<p class="shop-error my-error">{{ . }}</p>{{ end }}
      <button type="button" data-go="0" hidden>Back</button>
      <button type="button" class="my-button" data-go="2" hidden>Continue to overview</button>
    </section>

    <section data-step>
      <h2 tabindex="-1">3. {{ $text.Translate "Your order" "shop" }}</h2>
      <div data-shop-part="summary">
        <input type="hidden" name="expected_total" value="{{ $total }}">
        <table>
          {{ range $shop.Cart.Positions }}<tr><td>{{ .Quantity }} × {{ .Title }}</td><td>{{ .LineFormat }}</td></tr>{{ end }}
          {{ if $shop.Shipping.Key }}<tr><td>{{ $text.Translate "Shipping" "shop" }}: {{ $shop.Shipping.Title }}</td><td>{{ $shop.Shipping.FeeFormat }}</td></tr>{{ end }}
          <tr><th>{{ $text.Translate "Total" "shop" }}</th><th>{{ $shop.TotalFormat }}</th></tr>
          {{ range $shop.TaxLines }}<tr class="my-small"><td>{{ $text.Translate "incl. {rate} % VAT" "shop" (dict "rate" .Rate) }}</td><td>{{ .Format }}</td></tr>{{ end }}
        </table>
      </div>
      <label class="my-field">{{ $text.Translate "Message (optional)" "shop" }}
        <textarea name="note" maxlength="900" rows="3">{{ $form.Values.Get "note" }}</textarea></label>
      {{ range $name := slice "note" "code" "voucher" }}{{ with index $form.Errors $name }}<p class="shop-error my-error">{{ . }}</p>{{ end }}{{ end }}
      <label><input type="checkbox" name="terms" value="1" required{{ if $form.Values.Get "terms" }} checked{{ end }}> {{ $text.Translate "I accept the terms and the privacy policy." "shop" }}</label>
      {{ with index $form.Errors "terms" }}<p class="shop-error my-error">{{ . }}</p>{{ end }}
      <div class="my-small">{{ .Doc.Editable.Wysiwyg "terms" }}</div>
      <button type="button" data-go="1" hidden>Back</button>
      <button type="submit" class="my-button" name="action" value="order"{{ if $form.Preview }} disabled{{ end }}>{{ $text.Translate "Order with obligation to pay" "shop" }}</button>
    </section>
  </form>
  {{ end }}
</section>
{{ end }}

{{ define "my-field" }}{{ $error := index .Form.Errors .Name }}
<label class="my-field">{{ .Label }}
  <input type="{{ .Type }}" name="{{ .Name }}" value="{{ or (.Form.Values.Get .Name) (index .Fill .Name) }}" autocomplete="{{ .Auto }}" maxlength="100"{{ if .Required }} required{{ end }}{{ if $error }} aria-invalid="true"{{ end }}>
  {{ with $error }}<span class="shop-error my-error">{{ . }}</span>{{ end }}
</label>
{{ end }}
```

![The first step of the checkout in its own layout.](images/own-checkout-1.png)

![The second step with shipping, payment and the extra field.](images/own-checkout-2.png)

![The third step with the overview and the button for the order.](images/own-checkout-3.png)

Four details are easy to miss:

- `expected_total` holds the total the visitor saw. If a price has changed in the meantime, the
  server does not store the order and shows the new total first.
- Keep the class `shop-error` on field errors. After an error the script then loads the
  amounts for the submitted country again.
- Write `type="submit"` on the order button. The script looks for it and locks the button while
  it loads new amounts.
- `terms_required` makes the server insist on the checkbox. Without this field an order also goes
  through without it.

These optional fields are also accepted. Leave them out or add them with `my-field`:
`company`, `phone`, `address_postal_box`, `billing_name`, `billing_street`, `billing_house_number`,
`billing_postal_box`, `billing_zip`, `billing_city`, `billing_country` and `voucher` for a gift voucher.
A separate button with `action` set to `voucher` checks the voucher without ordering.

The script for the steps:

`frontend/public/my-shop.js`

```js
(function () {
  "use strict";
  var form = document.querySelector("[data-my-steps]");
  if (!form) return;
  var steps = Array.from(form.querySelectorAll("[data-step]"));
  var current = 0;

  function show(index, focus) {
    current = index;
    steps.forEach(function (step, i) { step.hidden = i !== index; });
    if (focus) steps[index].querySelector("h2").focus();
  }
  function go(index) {
    var fields = Array.from(steps[current].querySelectorAll("input, select, textarea"));
    if (index < current || fields.every(function (field) { return field.reportValidity(); })) show(index, true);
  }

  form.querySelectorAll("[data-go]").forEach(function (button) {
    button.hidden = false;
    button.addEventListener("click", function () { go(Number(button.dataset.go)); });
  });
  // The enter key continues to the next step instead of sending the order.
  form.addEventListener("keydown", function (event) {
    if (event.key !== "Enter" || !event.target.matches("input") || current === steps.length - 1) return;
    event.preventDefault();
    go(current + 1);
  });

  // After an error, open the first step that contains one. A new total
  // belongs to the last step.
  var failed = steps.findIndex(function (step) { return step.querySelector(".my-error"); });
  if (failed < 0) failed = document.querySelector(".my-error.is-error") ? steps.length - 1 : 0;
  show(failed);
})();
```

## Create the order page

The visitor lands here after ordering and later opens the page from the mail.

`templates/site/documents/shop-confirm.html`

```html
{{ define "content" }}
<link rel="stylesheet" href="/static/my-shop.css">
<script src="/b/shop/shop.js" defer></script>
{{ $shop := .Controller }}{{ $text := .Doc.Translation }}
<section class="my-shop"{{ if $shop.Ordered }} data-shop-ordered{{ end }}>
{{ if $shop.Valid }}{{ with $shop.View }}
  <h1>{{ if $shop.Ordered }}{{ $text.Translate "Thank you for your order" "shop" }}{{ else }}{{ $text.Translate "Your order" "shop" }}{{ end }}</h1>
  <p>{{ $text.Translate "Order number" "shop" }} <strong>{{ .Number }}</strong> · {{ .Status }}</p>
  {{ with $.Form.Flash }}<p class="my-note" role="status">{{ . }}</p>{{ end }}
  {{ with index $.Form.Errors "order" }}<p class="my-error" role="alert">{{ . }}</p>{{ end }}

  {{ if $shop.CanConfirm }}
  <form method="post">
    <input type="hidden" name="_csrf" value="{{ $.Form.Token }}">
    <input type="hidden" name="order" value="{{ $shop.OrderID }}">
    <input type="hidden" name="token" value="{{ $shop.Token }}">
    <button type="submit" class="my-button"{{ if $.Form.Preview }} disabled{{ end }}>{{ $text.Translate "Confirm order" "shop" }}</button>
  </form>
  {{ else if and .Open (not $shop.Online) (not $shop.MailFailed) }}<p class="my-note">{{ $text.Translate "We have sent you an email. Please confirm your order with the link in it." "shop" }}</p>{{ end }}

  {{ if $shop.MailFailed }}<p class="my-note" role="status">{{ $text.Translate "Your order has been received, but the email could not be sent. You do not need to order again." "shop" }}</p>{{ end }}
  {{ if $shop.PaymentError }}<p class="my-error" role="alert">{{ $text.Translate "The payment was not completed. Please try again." "shop" }}</p>{{ end }}
  {{ with $shop.PayURL }}<a class="my-button" href="{{ . }}" rel="nofollow">{{ $text.Translate "Pay now" "shop" }}</a>{{ end }}
  {{ range $shop.Vouchers }}<p class="my-note">{{ $text.Translate "Gift voucher" "shop" }}: <code>{{ .Code }}</code> {{ .Amount }}</p>{{ end }}
  {{ if and .Held (not $shop.MailFailed) }}<p class="my-note">{{ $text.Translate "This order has personal terms. The email shows the prices." "shop" }}</p>{{ end }}

  <table>
    {{ range .Items }}<tr><td>{{ .Quantity }} × {{ .Title }}</td><td>{{ .TotalFormat }}</td></tr>{{ end }}
    {{ if .ShippingTitle }}<tr><td>{{ $text.Translate "Shipping" "shop" }}: {{ .ShippingTitle }}</td><td>{{ .Shipping }}</td></tr>{{ end }}
    {{ if .Total }}<tr><th>{{ $text.Translate "Total" "shop" }}</th><th>{{ .Total }}</th></tr>{{ end }}
    {{ if .Voucher }}<tr><td>{{ $text.Translate "Amount due" "shop" }}</td><td>{{ .Due }}</td></tr>{{ end }}
  </table>
  <p class="my-lines">{{ .Name }}{{ if not .Pickup }}
{{ .Address }}{{ end }}</p>
  <p>{{ .Payment }} {{ .PaymentNote }}</p>
  {{ with .Note }}<p class="my-lines">{{ . }}</p>{{ end }}
  {{ with $shop.PDF }}<a class="my-button" href="{{ . }}">{{ $text.Translate "Invoice as PDF" "shop" }}</a>{{ end }}
{{ end }}{{ else }}
  <h1>{{ $text.Translate "Your order" "shop" }}</h1>
  <p>{{ $text.Translate "This confirmation link is invalid or has expired." "shop" }}</p>
{{ end }}
</section>
{{ end }}
```

![The order page with the number, the positions and the note.](images/own-order.png)

Keep `CanConfirm`. Guests confirm their order here with the link from the mail. `MailFailed` (from Shop
beta.13) says that the order is stored but no mail was sent, so that nobody orders twice. The form for a
return is in the
[template of the bundle](../templates/site/documents/shop-confirm.html).

## Add the design

`frontend/public/my-shop.css`

```css
.my-shop { max-width: 58rem; margin: 0 auto; padding: 3rem 1.5rem; }
.my-shop, .my-product { --my-ink: #16302b; --my-accent: #d9481c; --my-line: #d8d2c4; color: var(--my-ink); }
.my-product { display: grid; grid-template-columns: repeat(auto-fit, minmax(20rem, 1fr)); background: #f4efe4; }
.my-stage { display: flex; overflow-x: auto; scroll-snap-type: x mandatory; }
.my-stage img { flex: 0 0 100%; width: 100%; height: min(80vh, 46rem); object-fit: cover; scroll-snap-align: start; }
.my-panel { padding: clamp(1.5rem, 5vw, 4rem); align-self: center; }
.my-shop :is(h1, h2, h3, p, table) { margin-block: 0 1.25rem; }
.my-shop :is(h3, table + .my-field) { margin-top: 1.5rem; }
.my-price { font-size: 1.5rem; font-weight: 700; }
.my-small { font-size: .85rem; }
.my-lines { white-space: pre-line; }
.my-note { padding: .8rem 1rem; background: #e4ecd9; }
.my-error { display: block; color: #a3210b; }
.my-field { display: grid; gap: .3rem; margin: 1rem 0; }
.my-field input, .my-field select, .my-field textarea { width: 100%; padding: .7rem; border: 1px solid #77827c; background: #fff; font: inherit; }
.my-row { display: grid; grid-template-columns: repeat(auto-fit, minmax(12rem, 1fr)); gap: 0 1rem; }
.my-button { display: inline-block; margin: .5rem 0; padding: .9rem 1.6rem; border: 0; background: var(--my-ink); color: #fff; font: inherit; font-weight: 700; text-decoration: none; cursor: pointer; }
.my-button[hidden] { display: none; }
.my-choices { display: flex; flex-wrap: wrap; gap: .5rem; margin: 1rem 0; padding: 0; border: 0; }
.my-choices input { position: absolute; opacity: 0; }
.my-choices span { display: grid; padding: .6rem 1rem; border: 2px solid var(--my-line); background: #fff; }
.my-choices input:checked + span { border-color: var(--my-accent); }
.my-choices input:focus-visible + span { outline: 3px solid var(--my-ink); outline-offset: 2px; }
.my-choices input:disabled + span { opacity: .5; text-decoration: line-through; }
.my-position { display: grid; grid-template-columns: 6rem 1fr 6rem auto auto; gap: 1rem; align-items: center; padding: 1rem 0; border-bottom: 1px solid var(--my-line); }
.my-position img { width: 6rem; aspect-ratio: 1; object-fit: cover; }
.my-end { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 2rem; margin-top: 2rem; }
.my-option { display: grid; grid-template-columns: auto 1fr auto; gap: 1rem; align-items: center; margin: .5rem 0; padding: 1rem; border: 1px solid var(--my-line); }
.my-option:has(:checked) { border-color: var(--my-accent); box-shadow: inset 0 0 0 1px var(--my-accent); }
.my-shop table { width: 100%; border-collapse: collapse; }
.my-shop :is(td, th) { padding: .6rem 0; border-bottom: 1px solid var(--my-line); text-align: left; }
.my-shop :is(td, th):last-child { text-align: right; }
@media (max-width: 40rem) { .my-position { grid-template-columns: 4rem 1fr; } .my-position img { width: 4rem; } }
```

Files in `frontend/public` are available under `/static/` after the frontend build. Create the folder
if your project does not have one. You can also write the styles in the stylesheet of your website.

## Extend the template controller

You need Go code when the page should show something the shop does not know, or when you want
an extra field. Take over the controller of the bundle and add your part. All functions of
the shop stay as they are.

This example does three things:

- The cart shows how much is missing for free shipping.
- The checkout checks the extra field `delivery_day` and stores it in the note of the order.
- The checkout gets a layout without menus.

`controllers/shop.go`

```go
package controllers

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/site"
	"github.com/TonkaGo/TonkaGoShop/shop"
)

// freeShippingFrom is an amount in cents. Keep it equal to your shipping method.
const freeShippingFrom = 15000

var deliveryDays = []string{"Tuesday", "Thursday", "Saturday"}

// ShopPages extends the controllers of the shop. Pages that are not listed
// here keep the controller of the bundle.
func ShopPages() []site.Registration {
	var pages []site.Registration
	for _, page := range shop.Registrations() {
		switch page.Template {
		case "site/documents/shop-cart.html":
			page.Controller = withFreeShipping(page.Controller)
		case "site/documents/shop-checkout.html":
			page.Form = withDeliveryDay(page.Form)
			page.Layout = "site/shop-layout.html"
		default:
			continue
		}
		pages = append(pages, page)
	}
	return pages
}

// withFreeShipping adds a value for the template: .Controller.FreeShippingMissing
func withFreeShipping(next site.DocumentController) site.DocumentController {
	return func(ctx context.Context, request site.DocumentRequest) (map[string]any, error) {
		data, err := next(ctx, request)
		if err != nil {
			return nil, err
		}
		if cart, ok := data["Cart"].(shop.CartView); ok && cart.NeedsShipping && cart.Total < freeShippingFrom {
			data["FreeShippingMissing"] = shop.Price{Amount: freeShippingFrom - cart.Total, Currency: cart.Currency}.String()
		}
		return data, nil
	}
}

// withDeliveryDay checks the extra field before the shop stores the order.
func withDeliveryDay(next site.DocumentFormController) site.DocumentFormController {
	return func(ctx context.Context, request site.DocumentFormRequest) (site.FormResult, error) {
		day := request.Values.Get("delivery_day")
		if day == "" {
			return next(ctx, request)
		}
		if !slices.Contains(deliveryDays, day) {
			return site.FormResult{Errors: map[string]string{"delivery_day": "Please choose one of the days."}}, nil
		}
		// Work on a copy: after an error the form shows the original values.
		request.Values = maps.Clone(request.Values)
		request.Values.Set("note", strings.TrimSpace("Delivery day: "+day+"\n"+request.Values.Get("note")))
		return next(ctx, request)
	}
}
```

Register the pages in `cmd/tonkago/main.go`, next to the bundle:

```go
tonkago.WithBundle(shopbundle.Bundle()),
tonkago.WithControllers(controllers.ShopPages()),
```

The registration of the project replaces the one of the bundle for the same template. For one
website only, use `tonkago.WithSiteControllers("my-site", controllers.ShopPages())`.

To replace a controller completely, set your own function instead of calling `next`. Do this only
for pages that show something, such as the catalog. Always call `next` for the cart,
the checkout and the order page. It books stock and vouchers, checks the prices, creates the
order and sends the mail.

A field that you do not handle in a controller is ignored. The shop does not store it.

## Use a separate layout for the checkout

`templates/site/shop-layout.html`

```html
<!doctype html>
<html lang="{{ .Document.Language }}">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>{{ .Document.Title }}</title>
  {{ .Doc.SeoHead }}
  {{ .Doc.LayoutStyles "main" }}
</head>
<body>
  <main>{{ block "content" . }}{{ end }}</main>
  {{ .Doc.LayoutScripts "main" }}
</body>
</html>
```

If you do not need a controller, write the layout into the template instead:

```html
{{ define "extends" }}site/shop-layout.html{{ end }}
```

## Mails, texts and languages

The mails work like the pages. Put `shop-order-confirm.html`, `shop-order-status.html` or
`shop-login.html` into `templates/site/emails/` of your project. Keep the confirmation link.

`Translate "…" "shop"` uses the texts of the bundle in five languages. Editors can change them in
Studio under **Translations**. Do the same with your own texts, so that `Continue to delivery` also
appears in the language of the visitor. See
[Translations](https://tonkago.github.io/TonkaGoDocs/Core/translations/).

## Limits

- **Separate addresses for each step** are not included. The steps are areas of one page.
- **Extra fields** go into the note, as in the example. The class of the order has no free fields for them.
- **The PDF invoice** has a fixed layout. The invoice as a web page can be replaced.
- **Online payments** such as card, PayPal, iDEAL or TWINT need a [payment service](payments.md) that you connect.

## Features and locations

Hide parts that are switched off with [`.Controller.Features`](features.md#in-your-own-templates).
In a shop with several locations, show [`.Controller.Unavailable`](locations.md#in-your-own-checkout) in the checkout.

## Test before you publish

1. Build the project, restart it and open the shop pages.
2. Order as a guest, confirm with the link in the mail and check the order in Studio.
3. Order a product with variants, a service, and more pieces than are in stock.
4. Leave out a required field and check that the right step opens with the error.
5. Turn JavaScript off once. Ordering must still work.
6. After an update of the bundle, compare your templates with the new ones.

All values and field names are listed in the
[template contracts](contracts.md).

[Build your own layout](custom-layout.md) · [Shop overview](../README.md)
