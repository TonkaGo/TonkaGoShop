// The pages work without this script. It keeps the cart between pages,
// updates the checkout summary and names the countries.
(function () {
  "use strict";
  var KEY = "tonkago-shop-cart";
  function read() {
    try { return JSON.parse(localStorage.getItem(KEY)) || {}; } catch (e) { return {}; }
  }
  function write(cart) {
    try {
      if (cart) localStorage.setItem(KEY, JSON.stringify(cart));
      else localStorage.removeItem(KEY);
    } catch (e) { /* private mode: the address still holds the cart */ }
  }
  function all(selector, root) { return Array.prototype.slice.call((root || document).querySelectorAll(selector)); }

  // The signed cart holds products and quantities, no personal data.
  var page = document.querySelector("[data-shop-state]");
  if (page) {
    var pieces = Number(page.dataset.shopPieces) || 0;
    var opened = new URLSearchParams(location.search).has("cart");
    if (pieces) write({ state: page.dataset.shopState, pieces: pieces });
    else if (opened) write(null);
    else if (read().state) location.replace(location.pathname + "?" + read().state);
  }
  if (document.querySelector("[data-shop-ordered]")) write(null);

  var cart = read();
  var token = new URLSearchParams(cart.state || "").get("cart") || "";
  all("[data-shop-token]").forEach(function (field) { if (!field.value) field.value = token; });
  all("a[data-shop-cart]").forEach(function (link) {
    if (cart.state) link.search = "?" + cart.state;
    all("[data-shop-count]", link).forEach(function (badge) {
      badge.textContent = cart.pieces || "";
      badge.hidden = !cart.pieces;
    });
  });

  function nameCountries(root) {
    var names;
    try { names = new Intl.DisplayNames([document.documentElement.lang || "en"], { type: "region" }); } catch (e) { return; }
    all("select[data-shop-countries]", root).forEach(function (select) {
      var chosen = select.value;
      all("option", select).forEach(function (option) { if (option.value) option.textContent = names.of(option.value) || option.value; })
      all("option", select).sort(function (a, b) { return a.value && b.value ? a.textContent.localeCompare(b.textContent) : a.value ? 1 : -1; })
        .forEach(function (option) { select.appendChild(option); });
      select.value = chosen;
    });
  }
  nameCountries(document);

  document.addEventListener("change", function (event) {
    var field = event.target;
    if (!field.matches || !field.form) return;
    if (field.matches("[data-shop-submit]")) {
      var button = field.form.querySelector("[name=action][value=update]");
      if (field.form.requestSubmit) field.form.requestSubmit(button || undefined);
    }
    if (field.matches("[data-shop-refresh]")) refresh(field.form);
  });
  all("[data-shop-print]").forEach(function (button) { button.addEventListener("click", function () { window.print(); }); });

  // Prices come from the server: load the page for the new choice and take
  // over its methods and summary.
  var request = 0;
  function refresh(form) {
    var id = ++request, query = new URLSearchParams(location.search), data = new FormData(form);
    ["country", "shipping", "payment"].forEach(function (name) {
      if (data.get(name)) query.set(name, data.get(name)); else query.delete(name);
    });
    var submit = form.querySelector("button[type=submit]");
    submit.disabled = true;
    all("[data-shop-part]", form).forEach(function (part) { part.dataset.shopBusy = ""; });
    fetch(location.pathname + "?" + query, { credentials: "same-origin" }).then(function (response) {
      if (!response.ok) throw new Error(String(response.status));
      return response.text();
    }).then(function (html) {
      if (id !== request) return;
      var next = new DOMParser().parseFromString(html, "text/html");
      var focus = document.activeElement && document.activeElement.name ? [document.activeElement.name, document.activeElement.value] : null;
      all("[data-shop-part]", form).forEach(function (part) {
        var fresh = next.querySelector('[data-shop-part="' + part.dataset.shopPart + '"]');
        if (fresh) part.replaceWith(document.importNode(fresh, true));
      });
      if (focus) all("[name]", form).some(function (field) {
        if (field.name === focus[0] && field.value === focus[1]) { field.focus(); return true; }
        return false;
      });
    }).catch(function () { /* the server checks the total when the order is sent */ }).then(function () {
      if (id !== request) return;
      submit.disabled = false;
      all("[data-shop-busy]", form).forEach(function (part) { delete part.dataset.shopBusy; });
    });
  }
  // After an error the posted country can differ from the address.
  var checkout = document.querySelector("[data-shop-checkout]");
  if (checkout && checkout.querySelector(".shop-error, .is-error, [data-shop-info]")) refresh(checkout);
})();
