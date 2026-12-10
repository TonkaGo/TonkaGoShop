"use strict";
(function () {
  var CSRF = null;
  var API = "/admin/api/v1";

  function el(sel) { return document.querySelector(sel); }
  function notice(msg, kind) {
    var n = el("#notice");
    n.hidden = false;
    n.className = "notice " + (kind || "info");
    n.textContent = msg;
  }
  function clearNotice() { el("#notice").hidden = true; }
  function esc(v) {
    return String(v == null ? "" : v)
      .replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");
  }
  function badge(text, cls) {
    return '<span class="badge ' + esc(cls) + '">' + esc(text) + "</span>";
  }

  function loadCSRF() {
    return fetch("/admin/api/v1/auth/me", { credentials: "same-origin" })
      .then(function (r) { return r.json(); })
      .then(function (me) { CSRF = (me && me.csrf_token) || ""; });
  }
  function api(path, opts) {
    opts = opts || {};
    opts.credentials = "same-origin";
    opts.headers = Object.assign({}, opts.headers || {});
    if (opts.method && opts.method !== "GET") {
      opts.headers["X-CSRF-Token"] = CSRF || "";
      if (opts.json !== undefined) {
        opts.headers["Content-Type"] = "application/json";
        opts.body = JSON.stringify(opts.json);
      }
    }
    return fetch(API + path, opts).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (body) {
        if (!r.ok) {
          var e = new Error(body.message || body.error || ("HTTP " + r.status));
          e.status = r.status;
          throw e;
        }
        return body;
      });
    });
  }

  function displayTitle(data, fallback) {
    var t = data && data.title;
    if (t && typeof t === "object") {
      var keys = Object.keys(t).sort();
      for (var i = 0; i < keys.length; i++) {
        if (t[keys[i]]) return String(t[keys[i]]);
      }
    }
    if (typeof t === "string" && t) return t;
    return fallback || "";
  }
  function money(cents, currency) {
    if (cents == null || cents === "") return "";
    var cur = currency || "CHF";
    var n = Number(cents) / 100;
    return n.toFixed(2) + " " + cur;
  }
  function listText(v) {
    if (Array.isArray(v)) return v.join(", ");
    if (v == null) return "";
    return String(v);
  }
  function stockCell(data) {
    var s = data.stock;
    if (s == null || s === "") return "&ndash;";
    var label = String(s);
    if (Number(s) <= 5) return '<span class="stock-low">' + esc(label) + "</span>";
    return esc(label);
  }
  function fmtDate(iso) {
    if (!iso) return "";
    var d = new Date(iso);
    if (isNaN(d)) return String(iso);
    return d.toLocaleString("de-CH");
  }

  function gridAll(cls) {
    var rows = [], page = 1, perPage = 100;
    function next() {
      return api("/objects/grid?class=" + encodeURIComponent(cls) +
        "&per_page=" + perPage + "&page=" + page).then(function (res) {
        rows = rows.concat(res.items || []);
        if (page < (res.pages || 1)) { page++; return next(); }
        return rows;
      });
    }
    return next();
  }

  // The object detail carries the version history; the newest entry's
  // number is the optimistic-locking base_version the core expects.
  function getObject(id) {
    return api("/objects/" + id);
  }
  function baseVersion(detail) {
    var versions = detail.versions || [];
    return versions.length ? versions[0].number : 0;
  }
  function saveObject(id, data, note) {
    return getObject(id).then(function (detail) {
      var obj = detail.object || detail;
      var merged = Object.assign({}, obj.data || {}, data);
      return api("/objects/" + id, {
        method: "PUT",
        json: { data: merged, base_version: baseVersion(detail), note: note || null }
      });
    });
  }
  function publishAction(id, published) {
    return getObject(id).then(function (detail) {
      return api("/objects/" + id + (published ? "/publish" : "/unpublish"), {
        method: "POST",
        json: { base_version: baseVersion(detail) }
      });
    });
  }

  function initProducts() {
    var list = el("#list"), q = el("#q"), pub = el("#published");
    var rows = [];
    function render() {
      var term = (q.value || "").toLowerCase();
      var shown = rows.filter(function (r) {
        if (pub.value === "true" && !r.published) return false;
        if (pub.value === "false" && r.published) return false;
        if (!term) return true;
        var hay = (displayTitle(r.data, r.key) + " " + r.key + " " + r.path).toLowerCase();
        return hay.indexOf(term) >= 0;
      });
      if (!shown.length) {
        list.innerHTML = '<p class="muted">Keine Produkte gefunden.</p>';
        return;
      }
      var html = "<table><thead><tr><th>Produkt</th><th>Typ</th><th>Preis</th>" +
        "<th>Bestand</th><th>Kategorien</th><th>Status</th><th></th></tr></thead><tbody>";
      shown.forEach(function (r) {
        var d = r.data || {};
        var price = money(d.price, (d.currency || "CHF"));
        var eur = d.price_eur != null && d.price_eur !== ""
          ? "<br>" + money(d.price_eur, "EUR") : "";
        var slug = String(r.key || "").replace(/^\//, "");
        html += "<tr>" +
          "<td><strong>" + esc(displayTitle(d, r.key)) + "</strong><br>" +
            '<span class="muted">/' + esc(slug) + " &middot; " + esc(r.path || "") + "</span></td>" +
          "<td>" + esc(d.product_type || "kauf") + "</td>" +
          "<td>" + esc(price) + eur + "</td>" +
          "<td>" + stockCell(d) + "</td>" +
          "<td>" + esc(listText(d.categories)) + "</td>" +
          "<td>" + (r.published ? badge("ver\u00f6ffentlicht", "pub") : badge("Entwurf", "draft")) + "</td>" +
          '<td><button type="button" data-pub="' + r.id + '">' +
            (r.published ? "Zur&uuml;ckziehen" : "Ver&ouml;ffentlichen") + "</button></td>" +
          "</tr>";
      });
      html += "</tbody></table>";
      list.innerHTML = html;
      list.querySelectorAll("[data-pub]").forEach(function (btn) {
        btn.addEventListener("click", function () {
          var id = btn.getAttribute("data-pub");
          var row = rows.filter(function (r) { return String(r.id) === id; })[0];
          btn.disabled = true;
          publishAction(id, !row.published).then(function () {
            notice(row.published ? "Produkt zur&uuml;ckgezogen." : "Produkt ver&ouml;ffentlicht.", "success");
            load();
          }).catch(function (e) {
            notice("Ver&ouml;ffentlichungsstatus nicht gesetzt: " + e.message, "error");
            btn.disabled = false;
          });
        });
      });
    }
    function load() {
      clearNotice();
      list.textContent = "Lade Produkte \u2026";
      gridAll("shop_product").then(function (items) {
        rows = items;
        render();
      }).catch(function (e) {
        list.innerHTML = "";
        notice("Produkte konnten nicht geladen werden: " + e.message, "error");
      });
    }
    el("#reload").addEventListener("click", load);
    q.addEventListener("input", render);
    pub.addEventListener("change", render);
    load();
  }

  var ORDER_STATUSES = {
    requested: "Angefragt",
    confirmed: "Best\u00e4tigt",
    paid: "Bezahlt",
    shipped: "Versandt",
    cancelled: "Abgebrochen"
  };
  function statusBadge(s) {
    if (s === "open") s = "requested";
    return badge(ORDER_STATUSES[s] || (s || ""), "st-" + (s || ""));
  }
  function normStatus(d) {
    var s = d.status || "requested";
    return s === "open" ? "requested" : s;
  }

  function initOrders() {
    var list = el("#list"), q = el("#q"), status = el("#status"), summary = el("#summary");
    var dlg = el("#order-dialog"), editing = null;
    var rows = [];

    function render() {
      var term = (q.value || "").toLowerCase();
      var shown = rows.filter(function (r) {
        var d = r.data || {};
        if (status.value && normStatus(d) !== status.value) return false;
        if (!term) return true;
        var hay = ((d.product || d.product_title || d.product_key || "") + " " + (d.name || d.customer_name || "") +
          " " + (d.email || d.customer_email || "") + " " + (r.key || "")).toLowerCase();
        return hay.indexOf(term) >= 0;
      });
      var counts = {};
      rows.forEach(function (r) {
        var s = normStatus(r.data || {});
        counts[s] = (counts[s] || 0) + 1;
      });
      var parts = Object.keys(ORDER_STATUSES).filter(function (k) { return counts[k]; })
        .map(function (k) { return ORDER_STATUSES[k] + ": " + counts[k]; });
      summary.textContent = rows.length
        ? rows.length + " Bestellung(en)" + (parts.length ? " \u2014 " + parts.join(", ") : "")
        : "";
      if (!shown.length) {
        list.innerHTML = '<p class="muted">Keine Bestellungen gefunden.</p>';
        return;
      }
      var html = "<table><thead><tr><th>Bestellung</th><th>Kunde</th><th>Produkt</th>" +
        "<th>Menge</th><th>Betrag</th><th>Status</th><th>Eingegangen</th><th></th></tr></thead><tbody>";
      shown.forEach(function (r) {
        var d = r.data || {};
        html += "<tr>" +
          "<td><strong>" + esc(r.key) + "</strong><br><span class=\"muted\">" + esc(r.path || "") + "</span></td>" +
          "<td>" + esc(d.name || d.customer_name || "") + "<br><span class=\"muted\">" + esc(d.email || d.customer_email || "") + "</span></td>" +
          "<td>" + esc(d.product || d.product_title || d.product_key || "") + "</td>" +
          "<td>" + esc(d.quantity != null ? d.quantity : "") + "</td>" +
          "<td>" + esc(money(d.price_total != null ? d.price_total : (d.price != null ? d.price : d.unit_price), d.currency)) + "</td>" +
          "<td>" + statusBadge(d.status) + "</td>" +
          "<td>" + esc(fmtDate(r.created_at || r.updated_at)) + "</td>" +
          '<td><button type="button" data-edit="' + r.id + '">Bearbeiten</button></td>' +
          "</tr>";
      });
      html += "</tbody></table>";
      list.innerHTML = html;
      list.querySelectorAll("[data-edit]").forEach(function (btn) {
        btn.addEventListener("click", function () {
          var id = btn.getAttribute("data-edit");
          var row = rows.filter(function (r) { return String(r.id) === id; })[0];
          openDialog(row);
        });
      });
    }

    function openDialog(row) {
      editing = row;
      var d = row.data || {};
      el("#dlg-meta").textContent = row.key + " \u00b7 " + (row.path || "");
      var body = el("#dlg-body");
      var defs = [
        ["Kunde", d.name || d.customer_name || ""],
        ["E-Mail", d.email || d.customer_email || ""],
        ["Produkt", d.product || d.product_title || d.product_key || ""],
        ["Menge", d.quantity != null ? String(d.quantity) : ""],
        ["Betrag", money(d.price_total != null ? d.price_total : (d.price != null ? d.price : d.unit_price), d.currency)],
        ["Produkt-Schl&uuml;ssel", d.product_key || d.product || ""]
      ];
      if (d.unit_price != null && d.unit_price !== "") defs.push(["St\u00fcckpreis", money(d.unit_price, d.currency)]);
      if (d.discounts) defs.push(["Rabatte", String(d.discounts)]);
      if (d.code) defs.push(["Rabattcode", d.code]);
      if (d.shipping_method) defs.push(["Versandart", String(d.shipping_method)]);
      if (d.shipping_price != null && d.shipping_price !== "") defs.push(["Versandkosten", money(d.shipping_price, d.currency)]);
      if (d.payment_note) defs.push(["Zahlung", String(d.payment_note)]);
      else if (d.payment) defs.push(["Zahlung", String(d.payment)]);
      if (d.billing_address) defs.push(["Rechnungsadresse", String(d.billing_address)]);
      if (d.tracking_code) defs.push(["Tracking-Code", String(d.tracking_code)]);
      var cartItems = d.cart_items;
      if (Array.isArray(cartItems) && cartItems.length) {
        var posText = cartItems.map(function (e) {
          var cd = (e && e.data) || {};
          return (cd.title || cd.product || "") + " \u00d7" + (cd.quantity != null ? cd.quantity : "") +
            " = " + money(cd.price, d.currency);
        }).join(", ");
        if (posText) defs.push(["Positionen", posText]);
      }
      body.innerHTML = "<dl>" + defs.map(function (p) {
        return "<dt>" + p[0] + "</dt><dd>" + esc(p[1]) + "</dd>";
      }).join("") + "</dl>";
      el("#dlg-status").value = normStatus(d);
      el("#dlg-note").value = "";
      el("#dlg-tracking-code").value = d.tracking_code || "";
      el("#dlg-tracking-url").value = d.tracking_url || "";
      if (typeof dlg.showModal === "function") dlg.showModal();
      else dlg.setAttribute("open", "");
    }
    function closeDialog() {
      if (typeof dlg.close === "function") dlg.close();
      else dlg.removeAttribute("open");
    }
    el("#dlg-cancel").addEventListener("click", closeDialog);
    el("#dlg-send-tracking").addEventListener("click", function () {
      if (!editing) return;
      var code = (el("#dlg-tracking-code").value || "").trim();
      var url = (el("#dlg-tracking-url").value || "").trim();
      var patch = {};
      if (code) patch.tracking_code = code;
      if (url) patch.tracking_url = url;
      var btn = el("#dlg-send-tracking");
      btn.disabled = true;
      saveObject(editing.id, patch, "tracking").then(function () {
        // Send the shop order email document as tracking mail to
        // the customer (test_to path of the core email endpoint).
        var docMeta = document.querySelector('meta[name="shop-order-document-id"]');
        var docID = docMeta ? docMeta.getAttribute("content") : "";
        var to = (editing.data && (editing.data.email || editing.data.customer_email)) || "";
        if (!docID || !to) {
          throw new Error("Kein E-Mail-Dokument konfiguriert (TONKAGO_SHOP_ORDER_DOCUMENT_ID) oder keine Kunden-E-Mail auf der Bestellung.");
        }
        return api("/documents/" + docID + "/email/send", {
          method: "POST", json: { test_to: to }
        });
      }).then(function () {
        notice("Tracking gespeichert" + (code ? " (" + code + ")" : "") + ". E-Mail über das Studio-Log prüfen.", "success");
        closeDialog();
        load();
      }).catch(function (e) {
        notice("Tracking konnte nicht gesendet werden: " + e.message, "error");
      }).then(function () { btn.disabled = false; });
    });
    el("#dlg-save").addEventListener("click", function () {
      if (!editing) return;
      var newStatus = el("#dlg-status").value;
      var note = el("#dlg-note").value || null;
      var code = (el("#dlg-tracking-code").value || "").trim();
      var url = (el("#dlg-tracking-url").value || "").trim();
      var patch = { status: newStatus };
      if (code) patch.tracking_code = code;
      if (url) patch.tracking_url = url;
      var btn = el("#dlg-save");
      btn.disabled = true;
      saveObject(editing.id, patch, note).then(function () {
        notice("Bestellung " + editing.key + " auf \u00ab" +
          (ORDER_STATUSES[newStatus] || newStatus) + "\u00bb gesetzt.", "success");
        closeDialog();
        load();
      }).catch(function (e) {
        notice("Speichern fehlgeschlagen: " + e.message, "error");
      }).then(function () { btn.disabled = false; });
    });

    function load() {
      clearNotice();
      list.textContent = "Lade Bestellungen \u2026";
      gridAll("shop_order").then(function (items) {
        rows = items;
        render();
      }).catch(function (e) {
        list.innerHTML = "";
        notice("Bestellungen konnten nicht geladen werden: " + e.message, "error");
      });
    }
    el("#reload").addEventListener("click", load);
    q.addEventListener("input", render);
    status.addEventListener("change", render);
    load();
  }

  function initReservations() {
    var list = el("#list"), q = el("#q"), status = el("#status"), summary = el("#summary");
    var dlg = el("#order-dialog"), editing = null;
    var rows = [];
    function render() {
      var term = (q.value || "").toLowerCase();
      var shown = rows.filter(function (r) {
        var d = r.data || {};
        if (status.value && normStatus(d) !== status.value) return false;
        if (!term) return true;
        var hay = ((d.title || d.product || "") + " " + (d.name || "") + " " + (d.email || "") + " " + (r.key || "")).toLowerCase();
        return hay.indexOf(term) >= 0;
      });
      var counts = {};
      rows.forEach(function (r) { var s = normStatus(r.data || {}); counts[s] = (counts[s] || 0) + 1; });
      var parts = Object.keys(ORDER_STATUSES).filter(function (k) { return counts[k]; })
        .map(function (k) { return ORDER_STATUSES[k] + ": " + counts[k]; });
      summary.textContent = rows.length ? rows.length + " Reservierung(en)" + (parts.length ? " \u2014 " + parts.join(", ") : "") : "";
      if (!shown.length) { list.innerHTML = '<p class="muted">Keine Reservierungen gefunden.</p>'; return; }
      var html = "<table><thead><tr><th>Reservierung</th><th>Kunde</th><th>Produkt</th><th>Zeitraum</th><th>Tage</th><th>Betrag</th><th>Status</th><th></th></tr></thead><tbody>";
      shown.forEach(function (r) {
        var d = r.data || {};
        html += "<tr>" +
          "<td><strong>" + esc(r.key) + "</strong><br><span class=\"muted\">" + esc(r.path || "") + "</span></td>" +
          "<td>" + esc(d.name || "") + "<br><span class=\"muted\">" + esc(d.email || "") + "</span></td>" +
          "<td>" + esc(d.title || d.product || "") + "</td>" +
          "<td>" + esc(d.from_date || "") + " \u2013 " + esc(d.to_date || "") + "</td>" +
          "<td>" + esc(d.days != null ? d.days : "") + "</td>" +
          "<td>" + esc(money(d.price, d.currency)) + "</td>" +
          "<td>" + statusBadge(d.status) + "</td>" +
          '<td><button type="button" data-edit="' + r.id + '">Bearbeiten</button></td>' +
          "</tr>";
      });
      html += "</tbody></table>";
      list.innerHTML = html;
      list.querySelectorAll("[data-edit]").forEach(function (btn) {
        btn.addEventListener("click", function () {
          var id = btn.getAttribute("data-edit");
          var row = rows.filter(function (r) { return String(r.id) === id; })[0];
          openDialog(row);
        });
      });
    }
    function openDialog(row) {
      editing = row;
      var d = row.data || {};
      el("#dlg-meta").textContent = row.key + " \u00b7 " + (row.path || "");
      var defs = [
        ["Kunde", d.name || ""],
        ["E-Mail", d.email || ""],
        ["Produkt", d.title || d.product || ""],
        ["Von", d.from_date || ""],
        ["Bis", d.to_date || ""],
        ["Tage", d.days != null ? String(d.days) : ""],
        ["Betrag", money(d.price, d.currency)]
      ];
      el("#dlg-body").innerHTML = "<dl>" + defs.map(function (p) {
        return "<dt>" + p[0] + "</dt><dd>" + esc(p[1]) + "</dd>";
      }).join("") + "</dl>";
      el("#dlg-status").value = normStatus(d);
      el("#dlg-note").value = "";
      if (typeof dlg.showModal === "function") dlg.showModal(); else dlg.setAttribute("open", "");
    }
    function closeDialog() { if (typeof dlg.close === "function") dlg.close(); else dlg.removeAttribute("open"); }
    el("#dlg-cancel").addEventListener("click", closeDialog);
    el("#dlg-save").addEventListener("click", function () {
      if (!editing) return;
      var newStatus = el("#dlg-status").value;
      var note = el("#dlg-note").value || null;
      var btn = el("#dlg-save");
      btn.disabled = true;
      saveObject(editing.id, { status: newStatus }, note).then(function () {
        notice("Reservierung " + editing.key + " auf \u00ab" + (ORDER_STATUSES[newStatus] || newStatus) + "\u00bb gesetzt.", "success");
        closeDialog();
        load();
      }).catch(function (e) {
        notice("Speichern fehlgeschlagen: " + e.message, "error");
      }).then(function () { btn.disabled = false; });
    });
    function load() {
      clearNotice();
      list.textContent = "Lade Reservierungen \u2026";
      var contacts = {};
      // Customer PII lives on unpublished contact records (the published
      // reservation carries the window only); older rows may still hold
      // the fields inline.
      var contactFetch = gridAll("shop_reservation_contact")
        .then(function (list_) {
          list_.forEach(function (c) {
            var d = c.data || {};
            if (d.reservation != null) contacts[String(d.reservation)] = d;
          });
        })
        .catch(function () {});
      contactFetch.then(function () {
        gridAll("shop_reservation").then(function (items) {
          rows = items.map(function (r) {
            var d = r.data || {};
            var c = contacts[String(r.id)];
            return Object.assign({}, r, { data: Object.assign({}, d, {
              name: (c && c.name) || d.name || "",
              email: (c && c.email) || d.email || ""
            }) });
          });
          render();
        }).catch(function (e) {
          list.innerHTML = "";
          notice("Reservierungen konnten nicht geladen werden: " + e.message, "error");
        });
      });
    }
    el("#reload").addEventListener("click", load);
    q.addEventListener("input", render);
    status.addEventListener("change", render);
    load();
  }

  loadCSRF().then(function () {
    if (el("#published")) initProducts();
    if (el("#status")) {
      if (location.pathname.indexOf("reservations") >= 0) initReservations();
      else initOrders();
    }
  }).catch(function (e) {
    notice("Session konnte nicht geladen werden: " + e.message, "error");
  });
})();
