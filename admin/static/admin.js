"use strict";
(function () {
  var CSRF = null;
  var API = "/admin/api/v1";

  function el(sel) { return document.querySelector(sel); }
  function notice(msg, kind) {
    var n = el("#notice");
    n.hidden = false;
    n.className = "plugin-notice is-" + (kind || "info");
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

  // --- Countries (ISO 3166-1 alpha-2): searchable picker data.
  // Names mirror the studio's Intl.DisplayNames approach; flags are
  // regional-indicator emoji. Codes are stored upper-case.
  var COUNTRY_CODES = ["AD","AE","AF","AG","AI","AL","AM","AO","AQ","AR","AS","AT","AU","AW","AX","AZ","BA","BB","BD","BE","BF","BG","BH","BI","BJ","BL","BM","BN","BO","BQ","BR","BS","BT","BV","BW","BY","BZ","CA","CC","CD","CF","CG","CH","CI","CK","CL","CM","CN","CO","CR","CU","CV","CW","CX","CY","CZ","DE","DJ","DK","DM","DO","DZ","EC","EE","EG","EH","ER","ES","ET","FI","FJ","FK","FM","FO","FR","GA","GB","GD","GE","GF","GG","GH","GI","GL","GM","GN","GP","GQ","GR","GS","GT","GU","GW","GY","HK","HM","HN","HR","HT","HU","ID","IE","IL","IM","IN","IO","IQ","IR","IS","IT","JE","JM","JO","JP","KE","KG","KH","KI","KM","KN","KP","KR","KW","KY","KZ","LA","LB","LC","LI","LK","LR","LS","LT","LU","LV","LY","MA","MC","MD","ME","MF","MG","MH","MK","ML","MM","MN","MO","MP","MQ","MR","MS","MT","MU","MV","MW","MX","MY","MZ","NA","NC","NE","NF","NG","NI","NL","NO","NP","NR","NU","NZ","OM","PA","PE","PF","PG","PH","PK","PL","PM","PN","PR","PS","PT","PW","PY","QA","RE","RO","RS","RU","RW","SA","SB","SC","SD","SE","SG","SH","SI","SJ","SK","SL","SM","SN","SO","SR","SS","ST","SV","SX","SY","SZ","TC","TD","TF","TG","TH","TJ","TK","TL","TM","TN","TO","TR","TT","TV","TW","TZ","UA","UG","UM","US","UY","UZ","VA","VC","VE","VG","VI","VN","VU","WF","WS","YE","YT","ZA","ZM","ZW"];
  var countryDisplayNames = null;
  function countryName(code) {
    try {
      if (!countryDisplayNames) {
        countryDisplayNames = new Intl.DisplayNames(["de", "en"], { type: "region" });
      }
      var name = countryDisplayNames.of(code);
      if (name && name !== code) return name;
    } catch (e) { /* fall through to the code */ }
    return code;
  }
  function countryFlag(code) {
    var upper = String(code || "").toUpperCase();
    if (upper.length !== 2) return "";
    return String.fromCodePoint(0x1F1E6 + upper.charCodeAt(0) - 65, 0x1F1E6 + upper.charCodeAt(1) - 65);
  }
  // --- Flag crests (real SVGs served by the studio host at
  // /admin/flags/<code>.svg — lipis/flag-icons, MIT, same assets as
  // the studio pickers) ---
  function flagImg(code, size) {
    var upper = String(code || "").toUpperCase();
    if (upper.length < 2 || upper.length > 7 || !/^[A-Z0-9-]+$/.test(upper)) {
      var span = document.createElement("span");
      span.className = "flag-icon-fallback";
      span.textContent = upper || "?";
      return span;
    }
    var img = document.createElement("img");
    img.className = "flag-icon";
    img.alt = "";
    img.setAttribute("aria-hidden", "true");
    img.width = size || 18;
    img.height = Math.round((size || 18) * 0.75);
    img.loading = "lazy";
    img.draggable = false;
    img.src = "/admin/flags/" + upper.toLowerCase() + ".svg";
    img.addEventListener("error", function () {
      var fb = document.createElement("span");
      fb.className = "flag-icon-fallback";
      fb.textContent = upper;
      img.replaceWith(fb);
    });
    return img;
  }
  // Country combobox (mirrors the studio CountryPicker): the search
  // lives inside the field, typing filters, the list pops up below
  // — or above when the field sits at the viewport bottom (flip:
  // same geometry as studio PickerPopover). onPick(code) fires on
  // selection; getValue() reads the current code.
  function buildCountryPicker(initial, onPick) {
    var root = document.createElement("div");
    root.className = "country-picker-root";
    var field = document.createElement("div");
    field.className = "country-picker";
    root.appendChild(field);
    var selected = initial ? String(initial).toUpperCase() : "";
    var search = document.createElement("input");
    search.type = "search";
    search.className = "country-picker-search-input";
    search.placeholder = "Land suchen…";
    search.setAttribute("aria-label", "Land auswählen");
    search.setAttribute("autocomplete", "off");
    var toggle = document.createElement("button");
    toggle.type = "button";
    toggle.className = "country-picker-toggle";
    toggle.tabIndex = -1;
    toggle.setAttribute("aria-hidden", "true");
    toggle.textContent = "\u25BE";
    var popover = null;
    var options = [];
    var activeIndex = -1;
    function renderField() {
      field.innerHTML = "";
      if (selected) {
        var chip = document.createElement("span");
        chip.className = "country-chip";
        chip.appendChild(flagImg(selected));
        chip.appendChild(document.createTextNode(" " + countryName(selected)));
        var codeSpan = document.createElement("span");
        codeSpan.className = "country-chip-code";
        codeSpan.textContent = "(" + selected + ")";
        chip.appendChild(codeSpan);
        field.appendChild(chip);
      } else {
        var ph = document.createElement("span");
        ph.className = "country-picker-placeholder";
        ph.textContent = "Land wählen";
        field.appendChild(ph);
      }
      field.appendChild(search);
      field.appendChild(toggle);
    }
    function filteredOptions() {
      var q = (search.value || "").trim().toLowerCase();
      var list = countryOptionsSorted().map(function (code) {
        return { code: code, name: countryName(code) };
      });
      if (!q) return list;
      return list.filter(function (o) {
        return o.name.toLowerCase().indexOf(q) >= 0 || o.code.toLowerCase() === q;
      });
    }
    function closePopover() {
      if (popover) { popover.remove(); popover = null; }
      activeIndex = -1;
      document.removeEventListener("mousedown", onDocDown);
    }
    function onDocDown(event) {
      if (!root.contains(event.target)) closePopover();
    }
    function updatePlacement() {
      if (!popover) return;
      var rect = root.getBoundingClientRect();
      var margin = 8;
      var spaceBelow = window.innerHeight - margin - rect.bottom;
      var spaceAbove = rect.top - margin;
      var up = spaceBelow < 380 && spaceAbove > spaceBelow;
      popover.classList.toggle("country-picker-popover-up", up);
    }
    function openPopover() {
      if (popover) return;
      popover = document.createElement("div");
      popover.className = "country-picker-popover";
      var list = document.createElement("ul");
      list.className = "country-picker-list";
      popover.appendChild(list);
      root.appendChild(popover);
      options = filteredOptions();
      activeIndex = -1;
      renderList();
      updatePlacement();
      document.addEventListener("mousedown", onDocDown);
    }
    function renderList() {
      var list = popover.querySelector(".country-picker-list");
      list.innerHTML = "";
      if (!options.length) {
        var li = document.createElement("li");
        li.className = "country-picker-empty muted";
        li.textContent = "Keine Länder gefunden.";
        list.appendChild(li);
        return;
      }
      options.forEach(function (option, index) {
        var li = document.createElement("li");
        var btn = document.createElement("button");
        btn.type = "button";
        btn.className = "country-picker-option" +
          (option.code === selected ? " country-picker-option-selected" : "") +
          (index === activeIndex ? " country-picker-option-active" : "");
        btn.appendChild(flagImg(option.code));
        var name = document.createElement("span");
        name.className = "country-picker-name";
        name.textContent = option.name;
        btn.appendChild(name);
        var muted = document.createElement("span");
        muted.className = "muted";
        muted.textContent = "(" + option.code + ")";
        btn.appendChild(muted);
        if (option.code === selected) {
          var check = document.createElement("span");
          check.textContent = "\u2713";
          btn.appendChild(check);
        }
        btn.addEventListener("mouseenter", function () {
          activeIndex = index;
          renderList();
        });
        btn.addEventListener("click", function () { pick(option.code); });
        li.appendChild(btn);
        list.appendChild(li);
      });
    }
    function pick(code) {
      selected = code;
      search.value = "";
      renderField();
      closePopover();
      if (onPick) onPick(selected);
      search.focus();
    }
    search.addEventListener("focus", function () { openPopover(); });
    search.addEventListener("input", function () {
      openPopover();
      options = filteredOptions();
      activeIndex = options.length ? 0 : -1;
      renderList();
      updatePlacement();
    });
    search.addEventListener("keydown", function (event) {
      if (event.key === "Escape") { closePopover(); return; }
      if (event.key === "ArrowDown") {
        event.preventDefault();
        openPopover();
        if (options.length) {
          activeIndex = Math.min(activeIndex + 1, options.length - 1);
          renderList();
        }
      } else if (event.key === "ArrowUp") {
        event.preventDefault();
        if (activeIndex > 0) { activeIndex -= 1; renderList(); }
      } else if (event.key === "Enter" && activeIndex >= 0 && options[activeIndex]) {
        event.preventDefault();
        pick(options[activeIndex].code);
      }
    });
    toggle.addEventListener("click", function () {
      if (popover) closePopover(); else openPopover();
      search.focus();
    });
    window.addEventListener("resize", updatePlacement);
    window.addEventListener("scroll", updatePlacement, true);
    renderField();
    return {
      root: root,
      getValue: function () { return selected; },
      setValue: function (code) {
        selected = code ? String(code).toUpperCase() : "";
        renderField();
      },
      searchInput: search,
      destroy: function () {
        closePopover();
        window.removeEventListener("resize", updatePlacement);
        window.removeEventListener("scroll", updatePlacement, true);
      },
    };
  }

  // --- Structured address (mirrors studio AddressFields + shop
  // AddressParts): parts are stored as <prefix>_street etc.; the
  // legacy free-text field keeps the formatted one-liner.
  function formatAddressParts(parts) {
    var lines = [];
    if (parts.postal_box) lines.push("Postfach " + parts.postal_box);
    else if (parts.street) lines.push(parts.street + (parts.house_number ? " " + parts.house_number : ""));
    var city = ((parts.zip || "") + " " + (parts.city || "")).trim();
    if (city) lines.push(city);
    if (parts.country) lines.push(String(parts.country).toUpperCase());
    return lines.join(", ");
  }
  function addressPartsFromData(d, prefix) {
    var parts = {
      street: d[prefix + "_street"] || "",
      house_number: d[prefix + "_house_number"] || "",
      postal_box: d[prefix + "_postal_box"] || "",
      zip: d[prefix + "_zip"] || "",
      city: d[prefix + "_city"] || "",
      country: d[prefix + "_country"] || "",
    };
    if (!parts.street && !parts.postal_box && !parts.zip && !parts.city && !parts.country) {
      var legacy = prefix === "billing" ? (d.billing_address || "") : (d.address || "");
      if (legacy) parts.street = String(legacy);
    }
    return parts;
  }
  function buildAddressField(prefix, labelText, parts) {
    var wrap = document.createElement("div");
    wrap.className = "address-field-group";
    wrap.setAttribute("data-address-prefix", prefix);
    var title = document.createElement("span");
    title.className = "address-field-title";
    title.textContent = labelText;
    wrap.appendChild(title);
    function row(cls) {
      var r = document.createElement("div");
      r.className = "address-row " + cls;
      wrap.appendChild(r);
      return r;
    }
    function textField(container, name, label, value, wide) {
      var labelEl = document.createElement("label");
      labelEl.className = "address-field" + (wide ? " address-field-wide" : "");
      var span = document.createElement("span");
      span.textContent = label;
      var input = document.createElement("input");
      input.type = "text";
      input.name = prefix + "_" + name;
      input.value = value || "";
      labelEl.appendChild(span);
      labelEl.appendChild(input);
      container.appendChild(labelEl);
    }
    var streetRow = row("address-row-street");
    textField(streetRow, "street", "Strasse", parts.street, true);
    textField(streetRow, "house_number", "Hausnummer", parts.house_number, false);
    textField(wrap, "postal_box", "Postfach (optional)", parts.postal_box, true);
    var cityRow = row("address-row-city");
    textField(cityRow, "zip", "PLZ", parts.zip, false);
    textField(cityRow, "city", "Ort", parts.city, true);
    var countryLabel = document.createElement("label");
    countryLabel.className = "address-field";
    var countrySpan = document.createElement("span");
    countrySpan.textContent = "Land";
    var countrySelect = document.createElement("select");
    countrySelect.name = prefix + "_country";
    countrySelect.className = "address-country-select";
    var empty = document.createElement("option");
    empty.value = "";
    empty.textContent = "– bitte wählen –";
    countrySelect.appendChild(empty);
    countryOptionsSorted().forEach(function (code) {
      var option = document.createElement("option");
      option.value = code;
      option.textContent = countryFlag(code) + " " + countryName(code) + " (" + code + ")";
      countrySelect.appendChild(option);
    });
    countrySelect.value = (parts.country || "").toUpperCase();
    countryLabel.appendChild(countrySpan);
    countryLabel.appendChild(countrySelect);
    cityRow.appendChild(countryLabel);
    return wrap;
  }
  // readAddressValues folds a rendered address group back into the
  // save payload (structured parts + formatted legacy field).
  function readAddressValues(container, prefix, values) {
    var group = container.querySelector('[data-address-prefix="' + prefix + '"]');
    if (!group) return;
    var get = function (name) {
      var input = group.querySelector('[name="' + prefix + "_" + name + '"]');
      return input ? input.value.trim() : "";
    };
    var parts = {
      street: get("street"),
      house_number: get("house_number"),
      postal_box: get("postal_box"),
      zip: get("zip"),
      city: get("city"),
      country: get("country").toUpperCase(),
    };
    values[prefix + "_street"] = parts.street;
    values[prefix + "_house_number"] = parts.house_number;
    values[prefix + "_postal_box"] = parts.postal_box;
    values[prefix + "_zip"] = parts.zip;
    values[prefix + "_city"] = parts.city;
    values[prefix + "_country"] = parts.country;
    values[prefix === "billing" ? "billing_address" : "address"] = formatAddressParts(parts);
  }

  function countryOptionsSorted() {
    return COUNTRY_CODES.slice().sort(function (a, b) {
      return countryName(a).localeCompare(countryName(b), "de");
    });
  }
  // buildCountryRow renders one country+price row of the shipping
  // per-country price editor (select + price input + remove button).
  function buildCountryRow(country, price) {
    var row = document.createElement("div");
    row.className = "country-price-row";
    var picker = buildCountryPicker(country || "", function (code) {
      hidden.value = code;
      syncHidden();
    });
    picker.root.style.flex = "1";
    picker.root.style.minWidth = "0";
    var hidden = document.createElement("input");
    hidden.type = "hidden";
    hidden.className = "country-price-code";
    hidden.value = (country || "").toUpperCase();
    var input = document.createElement("input");
    input.type = "number";
    input.className = "country-price-input";
    input.placeholder = "Preis (Rappen)";
    input.setAttribute("aria-label", "Preis in Rappen");
    input.value = price == null ? "" : String(price);
    input.addEventListener("input", syncHidden);
    var remove = document.createElement("button");
    remove.type = "button";
    remove.textContent = "Entfernen";
    remove.addEventListener("click", function () { row.remove(); syncHidden(); });
    row.appendChild(picker.root);
    row.appendChild(hidden);
    row.appendChild(input);
    row.appendChild(remove);
    // Keep the editor-level hidden mirror in sync (dialogFieldValues
    // serializes from it).
    function syncHidden() {
      var editor = row.closest(".country-prices-editor");
      if (!editor) return;
      var mirror = editor.querySelector(".country-prices-hidden");
      if (!mirror) return;
      mirror.value = countryPriceRowsValue(editor);
    }
    return row;
  }
  // countryPriceRowsValue serializes the editor rows into the
  // country_prices JSON the backend expects.
  function countryPriceRowsValue(container) {
    var rows = [];
    container.querySelectorAll(".country-price-row").forEach(function (row) {
      var codeInput = row.querySelector(".country-price-code");
      var country = codeInput ? codeInput.value : "";
      var price = Number(row.querySelector(".country-price-input").value);
      if (country && !isNaN(price)) rows.push({ country: country, price: price });
    });
    return JSON.stringify(rows);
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
          var nested = body && body.error && typeof body.error.message === "string" ? body.error.message : "";
          var e = new Error(nested || body.message || (typeof body.error === "string" ? body.error : "") || ("HTTP " + r.status));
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

  // openObjectBtn renders the "open in studio" icon button for a row.
  // The shop admin runs in a sandboxed iframe WITHOUT allow-popups,
  // so target=_blank links are silently blocked by the browser.
  // Instead the click posts the bridge "open" action to the studio
  // host (pluginBridge), which opens a real studio tab — the
  // documented D3 path. The href stays as a progressive fallback
  // (direct page visits / new-tab contexts without the host).
  function openObjectBtn(id, label) {
    return '<a class="open-object" href="/admin/objects/' + encodeURIComponent(id) +
      '" data-open-object="' + encodeURIComponent(id) +
      '" title="' + esc(label || "Objekt im Studio öffnen") +
      '" aria-label="' + esc(label || "Objekt im Studio öffnen") + '">↗</a>';
  }
  function bridgeOpenObject(id) {
    var payload = { kind: "object", id: Number(id) };
    if (window.parent && window.parent !== window) {
      window.parent.postMessage(
        { "tonkago-bridge": true, version: 1, action: "open", nonce: "open-obj-" + id + "-" + Date.now(), payload: payload },
        window.location.origin
      );
      return true;
    }
    return false;
  }
  // Delegated handler: every [data-open-object] in the shop admin
  // tries the bridge first and only navigates if no host answered
  // within the same-frame fallback (direct visit outside studio).
  document.addEventListener("click", function (event) {
    var link = event.target && event.target.closest ? event.target.closest("[data-open-object]") : null;
    if (!link) return;
    if (bridgeOpenObject(link.getAttribute("data-open-object"))) {
      event.preventDefault();
    }
  });

  // Target restriction shared by discounts and payment methods: whom
  // does this rule apply to? "all" everyone, "customer" one customer
  // e-mail, "group" one shop_customer group.
  var TARGET_KINDS = [["all", "Alle Kunden"], ["customer", "Nur ein Kunde"], ["group", "Nur eine Kundengruppe"]];
  function targetLabel(target, email, group) {
    if (target === "customer") return email ? ("Kunde: " + email) : "Nur ein Kunde";
    if (target === "group") return group ? ("Gruppe: " + group) : "Nur eine Kundengruppe";
    return "Alle Kunden";
  }
  // Destination-country restriction (Stufe 4): optional ISO codes,
  // empty = everywhere. Shared by Versand (already had it) and
  // Zahlungsarten; products carry the same fields (countries +
  // visible_target) and are edited in the Studio object editor.
  function countryField(d) {
    var v = Array.isArray(d.countries) ? d.countries.join(", ")
      : (typeof d.countries === "string" ? d.countries : "");
    return { name: "countries", label: "Zielländer (kommagetrennt, leer = alle)", value: v, hint: "ISO-Codes, z. B. CH, DE, AT — im Studio als Länder-Selector pflegbar.", parse: function (x) { return x.split(/[,\s]+/).filter(Boolean).map(function (c) { return c.toUpperCase(); }); } };
  }

  function targetFields(d) {
    return [
      { name: "target", label: "Gilt für", type: "select", options: TARGET_KINDS, value: d.target || "all", hint: "Kunde/Gruppe wird im Checkout über die eingegebene E-Mail aufgelöst." },
      { name: "customer_email", label: "Kunden-E-Mail (nur bei »Nur ein Kunde«)", value: d.customer_email || "" },
      { name: "group", label: "Kundengruppe (nur bei »Nur eine Kundengruppe«)", value: d.group || "", hint: "Wird am Kundenobjekt (shop_customer) im Feld Gruppe gepflegt." }
    ];
  }

  // One-line visibility summary for the products list (Stufe 4):
  // countries + customer/group target; "alle" when unrestricted.
  function visibilityText(d) {
    var parts = [];
    var countries = Array.isArray(d.countries) ? d.countries.join(", ")
      : (typeof d.countries === "string" && d.countries ? d.countries : "");
    if (countries) parts.push("nur " + countries);
    var target = d.visible_target || "all";
    if (target === "customer") parts.push("nur Kunde " + (d.customer_email || ""));
    else if (target === "group") parts.push("nur Gruppe " + (d.group || ""));
    return parts.length ? parts.join("; ") : "alle";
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
        "<th>Bestand</th><th>Sichtbarkeit</th><th>Kategorien</th><th>Status</th><th></th></tr></thead><tbody>";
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
          "<td>" + esc(visibilityText(d)) + "</td>" +
          "<td>" + esc(listText(d.categories)) + "</td>" +
          "<td>" + (r.published ? badge("ver\u00f6ffentlicht", "pub") : badge("Entwurf", "draft")) + "</td>" +
          '<td>' + openObjectBtn(r.id, "Produkt im Studio öffnen") + ' <button type="button" data-pub="' + r.id + '">' +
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

  // --- Order positions (frozen cart_items snapshot) ---
  // One normalized position per cart_items entry; falls back to the
  // legacy single-product fields when no snapshot exists (old
  // orders before the cart). All renderers (list + dialog) share
  // this so a multi-product order always shows every position.
  function orderPositions(d) {
    var items = d && d.cart_items;
    if (Array.isArray(items) && items.length) {
      var out = [];
      items.forEach(function (e) {
        var cd = (e && e.data) || {};
        out.push({
          title: cd.title || cd.product || "",
          product: cd.product || "",
          quantity: cd.quantity != null ? Number(cd.quantity) : 1,
          unit: cd.unit_price,
          price: cd.price,
          discounts: cd.discounts || ""
        });
      });
      if (out.length) return out;
    }
    var product = (d && (d.product || d.product_title || d.product_key)) || "";
    if (!product) return [];
    return [{
      title: product, product: d.product_key || d.product || "", quantity: d.quantity != null ? Number(d.quantity) : 1,
      unit: d.unit_price, price: d.price_total != null ? d.price_total : d.price, discounts: d.discounts || ""
    }];
  }
  function orderTotal(d) {
    var positions = orderPositions(d);
    var sum = 0, ok = positions.length > 0;
    positions.forEach(function (pos) {
      var v = pos.price != null && pos.price !== "" ? Number(pos.price) : NaN;
      if (isNaN(v)) { ok = false; } else { sum += v; }
    });
    if (ok) {
      var ship = d.shipping_price != null && d.shipping_price !== "" ? Number(d.shipping_price) : 0;
      return { amount: sum + (isNaN(ship) ? 0 : ship), fromPositions: true };
    }
    var total = d.price_total != null ? d.price_total : (d.price != null ? d.price : d.unit_price);
    return { amount: total, fromPositions: false };
  }
  function positionsSearchText(r) {
    var d = r.data || {};
    return orderPositions(d).map(function (pos) {
      return (pos.title || "") + " " + (pos.product || "");
    }).join(" ");
  }
  function positionsTableHtml(d) {
    var positions = orderPositions(d);
    if (!positions.length) return '<p class="muted">Keine Positionen.</p>';
    var html = '<table class="order-positions-table"><thead><tr>' +
      "<th>Produkt</th><th>Menge</th><th>Stückpreis</th><th>Betrag</th></tr></thead><tbody>";
    positions.forEach(function (pos) {
      var label = pos.title || pos.product;
      if (pos.product && pos.title && pos.product !== pos.title) {
        label += ' <span class="muted">(' + esc(pos.product) + ")</span>";
      }
      html += "<tr><td><strong>" + esc(label) + "</strong>" +
        (pos.discounts ? '<br><em class="muted">' + esc(pos.discounts) + "</em>" : "") + "</td>" +
        "<td>" + esc(pos.quantity != null ? pos.quantity : "") + "</td>" +
        "<td>" + esc(money(pos.unit, d.currency)) + "</td>" +
        "<td>" + esc(money(pos.price, d.currency)) + "</td></tr>";
    });
    html += "</tbody>";
    var ship = d.shipping_price != null && d.shipping_price !== "" ? Number(d.shipping_price) : 0;
    if (!isNaN(ship) && ship > 0) {
      html += '<tfoot><tr><td colspan="3">Versand' +
        (d.shipping_method ? ' <span class="muted">(' + esc(d.shipping_method) + ")</span>" : "") +
        "</td><td>" + esc(money(ship, d.currency)) + "</td></tr>";
    }
    var total = orderTotal(d);
    html += '<tfoot><tr><th colspan="3">Gesamt</th><th>' +
      esc(money(total.amount, d.currency)) + "</th></tr></tfoot></table>";
    return html;
  }

  function initOrders() {
    var list = el("#list"), q = el("#q"), status = el("#status"), summary = el("#summary");
    var dlg = el("#order-dialog"), editing = null;
    var rows = [];

    var expanded = {};
    function render() {
      var term = (q.value || "").toLowerCase();
      var shown = rows.filter(function (r) {
        var d = r.data || {};
        if (status.value && normStatus(d) !== status.value) return false;
        if (!term) return true;
        var hay = ((d.product || d.product_title || d.product_key || "") + " " + positionsSearchText(r) + " " +
          (d.name || d.customer_name || "") +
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
      // Grouped cart overview: one collapsible group per order.
      // The header carries customer/status/total/date; expanding
      // reveals every frozen cart position (cart_items snapshot),
      // so a multi-product order reads as one order, not one row
      // per product.
      var html = '<div class="order-groups">';
      shown.forEach(function (r) {
        var d = r.data || {};
        var positions = orderPositions(d);
        var total = orderTotal(d);
        var isOpen = !!expanded[r.id];
        var posLabel = positions.length
          ? (positions.length === 1
              ? esc(positions[0].title || positions[0].product)
              : positions.length + " Positionen")
          : esc(d.product || d.product_title || d.product_key || "");
        html += '<section class="order-group' + (isOpen ? " open" : "") + '">' +
          '<div class="order-group-head">' +
            '<button type="button" class="order-group-toggle" data-toggle="' + esc(r.id) + '" aria-expanded="' + isOpen + '">' +
              '<span class="order-group-caret">' + (isOpen ? "\u25BE" : "\u25B8") + "</span>" +
              '<span class="order-group-title"><strong>' + esc(r.key) + "</strong>" +
                ' <span class="muted">' + esc(r.path || "") + "</span></span>" +
            "</button>" +
            '<span class="order-group-customer">' + esc(d.name || d.customer_name || "") +
              '<br><span class="muted">' + esc(d.email || d.customer_email || "") + "</span></span>" +
            '<span class="order-group-main"><strong>' + esc(posLabel) + "</strong>" +
              '<br><span class="muted">' + esc(fmtDate(r.created_at || r.updated_at)) + "</span></span>" +
            '<span class="order-group-total">' + statusBadge(d.status) +
              '<br><strong>' + esc(money(total.amount, d.currency)) + "</strong></span>" +
            '<span class="order-group-actions">' + openObjectBtn(r.id, "Bestellung im Studio \u00f6ffnen") +
              ' <button type="button" data-edit="' + esc(r.id) + '">Bearbeiten</button></span>' +
          "</div>" +
          (isOpen
            ? '<div class="order-group-body">' + positionsTableHtml(d) + "</div>"
            : "") +
          "</section>";
      });
      html += "</div>";
      list.innerHTML = html;
      list.querySelectorAll("[data-toggle]").forEach(function (btn) {
        btn.addEventListener("click", function () {
          var id = btn.getAttribute("data-toggle");
          expanded[id] = !expanded[id];
          render();
        });
      });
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
      var positions = orderPositions(d);
      var total = orderTotal(d);
      var defs = [
        ["Kunde", d.name || d.customer_name || ""],
        ["E-Mail", d.email || d.customer_email || ""],
        ["Betrag", money(total.amount, d.currency)]
      ];
      if (d.discounts) defs.push(["Rabatte", String(d.discounts)]);
      if (d.code) defs.push(["Rabattcode", d.code]);
      if (d.shipping_method) defs.push(["Versandart", String(d.shipping_method)]);
      if (d.payment_note) defs.push(["Zahlung", String(d.payment_note)]);
      else if (d.payment) defs.push(["Zahlung", String(d.payment)]);
      if (d.billing_address) defs.push(["Rechnungsadresse", String(d.billing_address)]);
      if (d.tracking_code) defs.push(["Tracking-Code", String(d.tracking_code)]);
      if (!positions.length) {
        defs.push(["Produkt", d.product || d.product_title || d.product_key || ""]);
        if (d.quantity != null) defs.push(["Menge", String(d.quantity)]);
        if (d.unit_price != null && d.unit_price !== "") defs.push(["St\u00fcckpreis", money(d.unit_price, d.currency)]);
      }
      var html = "<dl>" + defs.map(function (p) {
        return "<dt>" + p[0] + "</dt><dd>" + esc(p[1]) + "</dd>";
      }).join("") + "</dl>";
      if (positions.length) {
        html += '<h3 class="order-dlg-positions-title">Positionen (' + positions.length + ")</h3>" + positionsTableHtml(d);
      }
      body.innerHTML = html;
      el("#dlg-status").value = normStatus(d);
      el("#dlg-note").value = "";
      el("#dlg-tracking-code").value = d.tracking_code || "";
      el("#dlg-tracking-url").value = d.tracking_url || "";
      dlg.removeAttribute("hidden");
      dlg.classList.remove("studio-modal-hidden");
      var firstField = el("#dlg-status");
      if (firstField) firstField.focus();
    }
    function closeDialog() {
      dlg.setAttribute("hidden", "");
      dlg.classList.add("studio-modal-hidden");
    }
    el("#dlg-cancel").addEventListener("click", closeDialog);
    var dlgClose = el("#dlg-close");
    if (dlgClose) dlgClose.addEventListener("click", closeDialog);
    dlg.addEventListener("click", function (event) {
      if (event.target === event.currentTarget) closeDialog();
    });
    document.addEventListener("keydown", function (event) {
      if (event.key === "Escape" && !dlg.hasAttribute("hidden")) closeDialog();
    });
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

  // Requests do not block a window, booked reservations do (same rule
  // as loadReservations in shop/rental.go).
  function isBooked(s) {
    return ["requested", "cancelled", "expired"].indexOf(s) < 0;
  }

  function initReservations() {
    // The booked reservation in the way of giving row a booked status.
    function bookedOverlap(row, newStatus) {
      if (!isBooked(newStatus)) return null;
      var d = row.data || {};
      return rows.filter(function (r) {
        var o = r.data || {};
        return r.id !== row.id && o.product === d.product && isBooked(normStatus(o)) &&
          o.from_date <= d.to_date && d.from_date <= o.to_date;
      })[0] || null;
    }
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
          '<td>' + openObjectBtn(r.id, "Reservierung im Studio öffnen") + ' <button type="button" data-edit="' + r.id + '">Bearbeiten</button></td>' +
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
      dlg.removeAttribute("hidden");
      dlg.classList.remove("studio-modal-hidden");
      var firstField = el("#dlg-status");
      if (firstField) firstField.focus();
    }
    function closeDialog() {
      dlg.setAttribute("hidden", "");
      dlg.classList.add("studio-modal-hidden");
    }
    el("#dlg-cancel").addEventListener("click", closeDialog);
    var dlgClose = el("#dlg-close");
    if (dlgClose) dlgClose.addEventListener("click", closeDialog);
    dlg.addEventListener("click", function (event) {
      if (event.target === event.currentTarget) closeDialog();
    });
    document.addEventListener("keydown", function (event) {
      if (event.key === "Escape" && !dlg.hasAttribute("hidden")) closeDialog();
    });
    el("#dlg-save").addEventListener("click", function () {
      if (!editing) return;
      var newStatus = el("#dlg-status").value;
      var note = el("#dlg-note").value || null;
      var btn = el("#dlg-save");
      var taken = bookedOverlap(editing, newStatus);
      if (taken) {
        closeDialog();
        notice("Der Zeitraum ist schon belegt: " + taken.key + " (" + taken.data.from_date + " \u2013 " + taken.data.to_date + ").", "error");
        return;
      }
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

  // --- shared settings dialog (shipping, discounts, customers) ---
  var dlgEditing = null; // {fields, save, load}
  function settingsDialog() { return el("#settings-dialog"); }
  function openSettingsDialog(opts) {
    dlgEditing = { fields: opts.fields, save: opts.save, load: dlgEditing ? dlgEditing.load : null };
    var dlg = settingsDialog();
    el("#dlg-title").textContent = opts.title;
    el("#dlg-meta").textContent = opts.meta || "";
    var body = el("#dlg-body");
    body.innerHTML = "";
    opts.fields.forEach(function (f) {
      var label = document.createElement("label");
      label.className = "field";
      var text = document.createElement("span");
      text.textContent = f.type === "address" ? "" : f.label;
      if (f.type !== "address") label.appendChild(text);
      var input;
      if (f.type === "countryprices") {
        // Per-country price editor: rows of country select + price
        // input; dialogFieldValues serializes via countryPriceRowsValue.
        input = document.createElement("div");
        input.className = "country-prices-editor";
        var host = document.createElement("div");
        host.className = "country-prices-rows";
        input.appendChild(host);
        var initial = [];
        try { initial = JSON.parse(f.value || "[]"); } catch (e) { initial = []; }
        if (Array.isArray(initial)) {
          initial.forEach(function (row) { host.appendChild(buildCountryRow(row.country, row.price)); });
        }
        var addBtn = document.createElement("button");
        addBtn.type = "button";
        addBtn.textContent = "Land hinzufügen";
        addBtn.addEventListener("click", function () { host.appendChild(buildCountryRow("", "")); });
        input.appendChild(addBtn);
        var hidden = document.createElement("input");
        hidden.type = "hidden";
        hidden.name = f.name;
        hidden.className = "country-prices-hidden";
        input.appendChild(hidden);
      } else if (f.type === "address") {
        // Structured address group (street/house/postfach/PLZ/Ort/Land
        // with searchable country select). Serialized by
        // readAddressValues keyed by the group prefix (f.prefix).
        var group = buildAddressField(f.prefix || "address", f.label, addressPartsFromData(f.value || {}, f.prefix || "address"));
        group.setAttribute("data-address-field", f.name || "");
        input = group;
      } else if (f.type === "select") {
        input = document.createElement("select");
        f.options.forEach(function (opt) {
          var option = document.createElement("option");
          option.value = opt[0];
          option.textContent = opt[1];
          input.appendChild(option);
        });
        input.value = f.value == null ? "" : String(f.value);
      } else if (f.type === "textarea") {
        input = document.createElement("textarea");
        input.rows = f.rows || 3;
        input.value = f.value == null ? "" : String(f.value);
      } else if (f.type === "checkbox") {
        input = document.createElement("input");
        input.type = "checkbox";
        input.checked = !!f.value;
      } else {
        input = document.createElement("input");
        input.type = f.type || "text";
        input.value = f.value == null ? "" : String(f.value);
      }
      input.name = f.name;
      if (f.placeholder) input.placeholder = f.placeholder;
      label.appendChild(input);
      if (f.hint) {
        var hint = document.createElement("span");
        hint.className = "muted";
        hint.textContent = f.hint;
        label.appendChild(hint);
      }
      body.appendChild(label);
    });
    dlg.removeAttribute("hidden");
    dlg.classList.remove("studio-modal-hidden");
    var first = body.querySelector("input, select, textarea") || el("#dlg-save");
    if (first) first.focus();
  }
  function closeSettingsDialog() {
    var dlg = settingsDialog();
    dlg.setAttribute("hidden", "");
    dlg.classList.add("studio-modal-hidden");
  }
  function dialogFieldValues() {
    var values = {};
    // Structured address groups serialize themselves.
    document.querySelectorAll("[data-address-prefix]").forEach(function (group) {
      readAddressValues(group.parentElement || document, group.getAttribute("data-address-prefix"), values);
    });
    var body = el("#dlg-body");
    dlgEditing.fields.forEach(function (f) {
      var input = body.querySelector("[name='" + f.name + "']");
      if (!input) return;
      if (f.type === "checkbox") values[f.name] = input.checked;
      else if (f.type === "countryprices") {
        var editor = body.querySelector(".country-prices-editor");
        values[f.name] = editor ? countryPriceRowsValue(editor) : input.value;
      }
      else if (f.parse) values[f.name] = f.parse(input.value);
      else values[f.name] = input.value;
    });
    return values;
  }
  function bindSettingsDialog() {
    el("#dlg-cancel").addEventListener("click", closeSettingsDialog);
    var closeBtn = el("#dlg-close");
    if (closeBtn) closeBtn.addEventListener("click", closeSettingsDialog);
    settingsDialog().addEventListener("click", function (event) {
      if (event.target === event.currentTarget) closeSettingsDialog();
    });
    document.addEventListener("keydown", function (event) {
      if (event.key === "Escape" && !settingsDialog().hasAttribute("hidden")) closeSettingsDialog();
    });
    el("#dlg-save").addEventListener("click", function () {
      if (!dlgEditing || !dlgEditing.save) return;
      var btn = el("#dlg-save");
      btn.disabled = true;
      dlgEditing.save(dialogFieldValues()).then(function () {
        closeSettingsDialog();
        if (typeof dlgEditing.load === "function") dlgEditing.load();
      }).catch(function (e) {
        notice("Speichern fehlgeschlagen: " + e.message, "error");
      }).then(function () { btn.disabled = false; });
    });
  }
  // Root object create: the core places parentless objects at the tree
  // root, so no folder lookup is needed.
  function createRootObject(classKey, key, data) {
    return api("/objects", {
      method: "POST",
      json: { kind: "object", key: key, class: classKey, data: localizeShipping(data) }
    });
  }
  // shop_shipping.title is a localized field: the core expects a
  // language map, so a plain string is wrapped into the default language.
  function localizeShipping(data) {
    if (data && typeof data.title === "string") {
      data = Object.assign({}, data);
      data.title = { de: data.title };
    }
    return data;
  }
  function deleteObject(id) {
    return api("/objects/" + id, { method: "DELETE" });
  }
  function slugKey(text) {
    var map = { "\u00e4": "ae", "\u00f6": "oe", "\u00fc": "ue", "\u00df": "ss", "\u00c4": "ae", "\u00d6": "oe", "\u00dc": "ue" };
    var slug = String(text || "").toLowerCase().trim();
    slug = slug.replace(/[a-z\u00e4\u00f6\u00fc\u00df\u00c4\u00d6\u00dc]/g, function (c) { return map[c] || c; });
    slug = slug.replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "");
    return slug || "eintrag";
  }  // --- Versandarten (shop_shipping) ---
  function initShipping() {
    var list = el("#list"), q = el("#q");
    var rows = [];
    function render() {
      var term = (q.value || "").toLowerCase();
      var shown = rows.filter(function (r) {
        if (!term) return true;
        return (displayTitle(r.data, r.key) + " " + r.key).toLowerCase().indexOf(term) >= 0;
      });
      if (!shown.length) {
        list.innerHTML = '<p class="muted">Keine Versandarten gefunden.</p>';
        return;
      }
      var html = "<table><thead><tr><th>Versandart</th><th>Preis</th><th>Staffel</th>" +
        "<th>Zielländer</th><th>Abholung</th><th>Aktiv</th><th></th></tr></thead><tbody>";
      shown.forEach(function (r) {
        var d = r.data || {};
        var grid = "";
        try {
          var parsed = JSON.parse(d.weight_grid || "");
          if (Array.isArray(parsed) && parsed.length) {
            grid = parsed.map(function (s) {
              return "bis " + (s.max_weight != null ? s.max_weight : "?") + " kg: " +
                money(s.price, d.currency);
            }).join(", ");
          }
        } catch (e) { grid = "(ung\u00fcltiges JSON)"; }
        var destinations = "";
        try {
          var destList = Array.isArray(d.countries) ? d.countries
            : (typeof d.countries === "string" && d.countries ? d.countries.split(/[,\s]+/) : []);
          if (destList.length) {
            destinations = destList.map(function (code) {
              return countryFlag(code) + " " + countryName(String(code).toUpperCase());
            }).join(", ");
          }
        } catch (e) { destinations = ""; }
        html += "<tr>" +
          "<td><strong>" + esc(displayTitle(d, r.key)) + "</strong><br>" +
            '<span class="muted">' + esc(r.key) + "</span></td>" +
          "<td>" + esc(money(d.price, d.currency)) + "</td>" +
          "<td>" + esc(grid) + "</td>" +
          "<td>" + esc(destinations || "Alle Länder") + "</td>" +
          "<td>" + (d.pickup ? "ja" : "nein") + "</td>" +
          "<td>" + (d.active ? badge("aktiv", "pub") : badge("inaktiv", "draft")) + "</td>" +
          '<td>' + openObjectBtn(r.id, "Versandart im Studio öffnen") + ' <button type="button" data-edit="' + r.id + '">Bearbeiten</button> ' +
            '<button type="button" data-del="' + r.id + '">L\u00f6schen</button></td>' +
          "</tr>";
      });
      html += "</tbody></table>";
      list.innerHTML = html;
      list.querySelectorAll("[data-edit]").forEach(function (btn) {
        btn.addEventListener("click", function () {
          var row = rows.filter(function (r) { return String(r.id) === btn.getAttribute("data-edit"); })[0];
          openEdit(row);
        });
      });
      list.querySelectorAll("[data-del]").forEach(function (btn) {
        btn.addEventListener("click", function () {
          var id = btn.getAttribute("data-del");
          var row = rows.filter(function (r) { return String(r.id) === id; })[0];
          if (!window.confirm("Versandart \u00ab" + displayTitle(row.data, row.key) + "\u00bb l\u00f6schen?")) return;
          btn.disabled = true;
          deleteObject(id).then(function () {
            notice("Versandart gel\u00f6scht.", "success");
            load();
          }).catch(function (e) {
            notice("L\u00f6schen fehlgeschlagen: " + e.message, "error");
            btn.disabled = false;
          });
        });
      });
    }
    function openEdit(row) {
      var d = row.data || {};
      openSettingsDialog({
        title: "Versandart bearbeiten",
        meta: row.key,
        fields: [
          { name: "title", label: "Titel", value: displayTitle(d, ""), hint: "Wird im Checkout angezeigt." },
          { name: "price", label: "Grundpreis (Rappen)", type: "number", value: d.price, parse: function (v) { return v === "" ? 0 : Number(v); } },
          { name: "currency", label: "W\u00e4hrung", value: d.currency || "CHF" },
          { name: "pickup", label: "Abholung (ohne Versand)", type: "checkbox", value: d.pickup },
          { name: "weight_grid", label: "Gewichte-Staffel (JSON)", type: "textarea", rows: 3, value: d.weight_grid || "", placeholder: '[{"max_weight":1,"price":590}]' },
          { name: "countries", label: "Zielländer (kommagetrennt, leer = alle)", value: Array.isArray(d.countries) ? d.countries.join(", ") : (d.countries || ""), hint: "ISO-Codes, z. B. CH, DE, AT — im Studio als Länder-Selector pflegbar.", parse: function (v) { return v.split(/[,\s]+/).filter(Boolean).map(function (c) { return c.toUpperCase(); }); } },
          { name: "country_prices", label: "Preise pro Land", type: "countryprices", value: typeof d.country_prices === "string" ? d.country_prices : JSON.stringify(d.country_prices || []), hint: "Überschreibt Grundpreis/Staffel für dieses Zielland." },
          { name: "active", label: "Aktiv im Checkout", type: "checkbox", value: d.active }
        ],
        save: function (values) {
          return saveObject(row.id, localizeShipping(values), "shipping").then(function () {
            notice("Versandart gespeichert.", "success");
          });
        }
      });
    }
    function openCreate() {
      openSettingsDialog({
        title: "Versandart anlegen",
        meta: "Wird unver\u00f6ffentlicht angelegt; der Checkout nutzt nur aktive Versandarten.",
        fields: [
          { name: "key", label: "Schl\u00fcssel", value: "", hint: "Kleinbuchstaben, Ziffern und Bindestriche \u2014 z. B. versand-standard." },
          { name: "title", label: "Titel", value: "" },
          { name: "price", label: "Grundpreis (Rappen)", type: "number", value: 0, parse: function (v) { return v === "" ? 0 : Number(v); } },
          { name: "currency", label: "W\u00e4hrung", value: "CHF" },
          { name: "pickup", label: "Abholung (ohne Versand)", type: "checkbox", value: false },
          { name: "weight_grid", label: "Gewichte-Staffel (JSON)", type: "textarea", rows: 3, value: "", placeholder: '[{"max_weight":1,"price":590}]' },
          { name: "countries", label: "Zielländer (kommagetrennt, leer = alle)", value: "", hint: "ISO-Codes, z. B. CH, DE, AT.", parse: function (v) { return v.split(/[,\s]+/).filter(Boolean).map(function (c) { return c.toUpperCase(); }); } },
          { name: "country_prices", label: "Preise pro Land", type: "countryprices", value: "[]", hint: "Überschreibt Grundpreis/Staffel für dieses Zielland." },
          { name: "active", label: "Aktiv im Checkout", type: "checkbox", value: true }
        ],
        save: function (values) {
          var key = slugKey(values.key);
          delete values.key;
          return createRootObject("shop_shipping", key, values).then(function () {
            notice("Versandart \u00ab" + key + "\u00bb angelegt.", "success");
          });
        }
      });
    }
    function load() {
      clearNotice();
      list.textContent = "Lade Versandarten \u2026";
      gridAll("shop_shipping").then(function (items) {
        rows = items;
        render();
      }).catch(function (e) {
        list.innerHTML = "";
        notice("Versandarten konnten nicht geladen werden: " + e.message, "error");
      });
    }
    el("#reload").addEventListener("click", load);
    el("#create").addEventListener("click", openCreate);
    q.addEventListener("input", render);
    bindSettingsDialog();
    dlgEditing = dlgEditing || {};
    dlgEditing.load = load;
    load();
  }  // --- Rabatte (shop_discount) ---
  var DISCOUNT_KINDS = [["quantity", "Mengenrabatt"], ["period", "Zeitraum"], ["code", "Rabattcode"]];
  function initDiscounts() {
    var list = el("#list"), q = el("#q");
    var rows = [];
    function render() {
      var term = (q.value || "").toLowerCase();
      var shown = rows.filter(function (r) {
        if (!term) return true;
        var d = r.data || {};
        return ((d.code || "") + " " + r.key).toLowerCase().indexOf(term) >= 0;
      });
      if (!shown.length) {
        list.innerHTML = '<p class="muted">Keine Rabatte gefunden.</p>';
        return;
      }
      var html = "<table><thead><tr><th>Rabatt</th><th>Art</th><th>Prozent</th>" +
        "<th>Mindestmenge</th><th>Zeitraum</th><th>Code</th><th>Gilt für</th><th>Aktiv</th><th></th></tr></thead><tbody>";
      shown.forEach(function (r) {
        var d = r.data || {};
        var kindLabel = d.kind || "";
        DISCOUNT_KINDS.forEach(function (k) { if (k[0] === d.kind) kindLabel = k[1]; });
        var period = (d.valid_from || "") + (d.valid_to ? " \u2013 " + d.valid_to : "");
        html += "<tr>" +
          "<td><strong>" + esc(r.key) + "</strong></td>" +
          "<td>" + esc(kindLabel) + "</td>" +
          "<td>" + esc(d.percent != null ? d.percent + " %" : "") + "</td>" +
          "<td>" + esc(d.min_quantity != null ? d.min_quantity : "") + "</td>" +
          "<td>" + esc(period) + "</td>" +
          "<td>" + esc(d.code || "") + "</td>" +
          "<td>" + esc(targetLabel(d.target, d.customer_email, d.group)) + "</td>" +
          "<td>" + (d.active ? badge("aktiv", "pub") : badge("inaktiv", "draft")) + "</td>" +
          '<td>' + openObjectBtn(r.id, "Rabatt im Studio öffnen") + ' <button type="button" data-edit="' + r.id + '">Bearbeiten</button> ' +
            '<button type="button" data-del="' + r.id + '">L\u00f6schen</button></td>' +
          "</tr>";
      });
      html += "</tbody></table>";
      list.innerHTML = html;
      list.querySelectorAll("[data-edit]").forEach(function (btn) {
        btn.addEventListener("click", function () {
          var row = rows.filter(function (r) { return String(r.id) === btn.getAttribute("data-edit"); })[0];
          openEdit(row);
        });
      });
      list.querySelectorAll("[data-del]").forEach(function (btn) {
        btn.addEventListener("click", function () {
          var id = btn.getAttribute("data-del");
          var row = rows.filter(function (r) { return String(r.id) === id; })[0];
          if (!window.confirm("Rabatt \u00ab" + row.key + "\u00bb l\u00f6schen?")) return;
          btn.disabled = true;
          deleteObject(id).then(function () {
            notice("Rabatt gel\u00f6scht.", "success");
            load();
          }).catch(function (e) {
            notice("L\u00f6schen fehlgeschlagen: " + e.message, "error");
            btn.disabled = false;
          });
        });
      });
    }
    function openEdit(row) {
      var d = row.data || {};
      openSettingsDialog({
        title: "Rabatt bearbeiten",
        meta: row.key,
        fields: [
          { name: "kind", label: "Art", type: "select", options: DISCOUNT_KINDS, value: d.kind || "quantity" },
          { name: "percent", label: "Prozent (1-100)", type: "number", value: d.percent, parse: function (v) { return v === "" ? 0 : Number(v); } },
          { name: "min_quantity", label: "Mindestmenge", type: "number", value: d.min_quantity, parse: function (v) { return v === "" ? 1 : Number(v); } },
          { name: "valid_from", label: "G\u00fcltig ab", type: "date", value: d.valid_from },
          { name: "valid_to", label: "G\u00fcltig bis", type: "date", value: d.valid_to },
          { name: "code", label: "Rabattcode", value: d.code },
          { name: "active", label: "Aktiv", type: "checkbox", value: d.active }
        ].concat(targetFields(d)),
        save: function (values) {
          return saveObject(row.id, values, "discount").then(function () {
            notice("Rabatt gespeichert.", "success");
          });
        }
      });
    }
    function openCreate() {
      openSettingsDialog({
        title: "Rabatt anlegen",
        meta: "Wird unver\u00f6ffentlicht angelegt; aktiv wird der Rabatt \u00fcber den Schalter.",
        fields: [
          { name: "key", label: "Schl\u00fcssel", value: "", hint: "z. B. rabatt-weihnachten." },
          { name: "kind", label: "Art", type: "select", options: DISCOUNT_KINDS, value: "quantity" },
          { name: "percent", label: "Prozent (1-100)", type: "number", value: 10, parse: function (v) { return v === "" ? 0 : Number(v); } },
          { name: "min_quantity", label: "Mindestmenge", type: "number", value: 1, parse: function (v) { return v === "" ? 1 : Number(v); } },
          { name: "valid_from", label: "G\u00fcltig ab", type: "date", value: "" },
          { name: "valid_to", label: "G\u00fcltig bis", type: "date", value: "" },
          { name: "code", label: "Rabattcode", value: "" },
          { name: "active", label: "Aktiv", type: "checkbox", value: true }
        ].concat(targetFields({})),
        save: function (values) {
          var key = slugKey(values.key);
          delete values.key;
          return createRootObject("shop_discount", key, values).then(function () {
            notice("Rabatt \u00ab" + key + "\u00bb angelegt.", "success");
          });
        }
      });
    }
    function load() {
      clearNotice();
      list.textContent = "Lade Rabatte \u2026";
      gridAll("shop_discount").then(function (items) {
        rows = items;
        render();
      }).catch(function (e) {
        list.innerHTML = "";
        notice("Rabatte konnten nicht geladen werden: " + e.message, "error");
      });
    }
    el("#reload").addEventListener("click", load);
    el("#create").addEventListener("click", openCreate);
    q.addEventListener("input", render);
    bindSettingsDialog();
    dlgEditing = dlgEditing || {};
    dlgEditing.load = load;
    load();
  }  // --- Kunden (shop_customer) ---
  function initCustomers() {
    var list = el("#list"), q = el("#q"), summary = el("#summary");
    var rows = [];
    function render() {
      var term = (q.value || "").toLowerCase();
      var shown = rows.filter(function (r) {
        if (!term) return true;
        var d = r.data || {};
        return ((d.name || "") + " " + (d.email || "") + " " + r.key).toLowerCase().indexOf(term) >= 0;
      });
      summary.textContent = rows.length ? rows.length + " Kunde(n)" : "";
      if (!shown.length) {
        list.innerHTML = '<p class="muted">Keine Kunden gefunden.</p>';
        return;
      }
      var html = "<table><thead><tr><th>Kunde</th><th>E-Mail</th><th>Gruppe</th><th>Adresse</th><th>Rechnungsadresse</th><th></th></tr></thead><tbody>";
      shown.forEach(function (r) {
        var d = r.data || {};
        html += "<tr>" +
          "<td><strong>" + esc(d.name || "") + "</strong><br><span class=\"muted\">" + esc(r.key) + "</span></td>" +
          "<td>" + esc(d.email || "") + "</td>" +
          "<td>" + esc(d.group || "") + "</td>" +
          "<td>" + esc(String(d.address || "").replace(/\n/g, " \u00b7 ")) + "</td>" +
          "<td>" + esc(String(d.billing_address || "").replace(/\n/g, " \u00b7 ")) + "</td>" +
          '<td>' + openObjectBtn(r.id, "Kunde im Studio öffnen") + ' <button type="button" data-edit="' + r.id + '">Bearbeiten</button></td>' +
          "</tr>";
      });
      html += "</tbody></table>";
      list.innerHTML = html;
      list.querySelectorAll("[data-edit]").forEach(function (btn) {
        btn.addEventListener("click", function () {
          var row = rows.filter(function (r) { return String(r.id) === btn.getAttribute("data-edit"); })[0];
          openEdit(row);
        });
      });
    }
    function openEdit(row) {
      var d = row.data || {};
      openSettingsDialog({
        title: "Kunde bearbeiten",
        meta: row.key,
        fields: [
          { name: "name", label: "Name", value: d.name || "" },
          { name: "email", label: "E-Mail", type: "email", value: d.email || "" },
          { name: "address", label: "Lieferadresse", type: "address", prefix: "address", value: d },
          { name: "billing_address", label: "Rechnungsadresse", type: "address", prefix: "billing", value: d },
          { name: "group", label: "Kundengruppe", value: d.group || "", hint: "z. B. stammkunden — Rabatte und Zahlungsarten können auf die Gruppe zielen." }
        ],
        save: function (values) {
          return saveObject(row.id, values, "customer").then(function () {
            notice("Kunde gespeichert.", "success");
          });
        }
      });
    }
    function load() {
      clearNotice();
      list.textContent = "Lade Kunden \u2026";
      gridAll("shop_customer").then(function (items) {
        rows = items;
        render();
      }).catch(function (e) {
        list.innerHTML = "";
        notice("Kunden konnten nicht geladen werden: " + e.message, "error");
      });
    }
    el("#reload").addEventListener("click", load);
    q.addEventListener("input", render);
    bindSettingsDialog();
    dlgEditing = dlgEditing || {};
    dlgEditing.load = load;
    load();
  }

  // --- Einlösungen (shopredemption, schreibgeschützt) ---
  function initRedemptions() {
    var list = el("#list"), q = el("#q"), summary = el("#summary");
    var rows = [];
    function render() {
      var term = (q.value || "").toLowerCase();
      var shown = rows.filter(function (r) {
        if (!term) return true;
        var d = r.data || {};
        return ((d.code || "") + " " + (d.email || "") + " " + (d.order || "") + " " + r.key).toLowerCase().indexOf(term) >= 0;
      });
      summary.textContent = rows.length ? rows.length + " Einl\u00f6sung(s)" : "";
      if (!shown.length) {
        list.innerHTML = '<p class="muted">Keine Einl\u00f6sungen gefunden.</p>';
        return;
      }
      var html = "<table><thead><tr><th>Code</th><th>Bestellung</th><th>E-Mail</th><th>Betrag</th><th>Zeitpunkt</th><th></th></tr></thead><tbody>";
      shown.forEach(function (r) {
        var d = r.data || {};
        html += "<tr>" +
          "<td><strong>" + esc(d.code || "") + "</strong></td>" +
          "<td>" + esc(d.order || "") + "</td>" +
          "<td>" + esc(d.email || "") + "</td>" +
          "<td>" + esc(d.amount || "") + "</td>" +
          "<td>" + esc(fmtDate(r.created_at || r.updated_at)) + "</td>" +
          "<td>" + openObjectBtn(r.id, "Einl\u00f6sung im Studio \u00f6ffnen") + "</td>" +
          "</tr>";
      });
      html += "</tbody></table>";
      list.innerHTML = html;
    }
    function load() {
      clearNotice();
      list.textContent = "Lade Einl\u00f6sungen \u2026";
      gridAll("shopredemption").then(function (items) {
        rows = items;
        render();
      }).catch(function (e) {
        list.innerHTML = "";
        notice("Einl\u00f6sungen konnten nicht geladen werden: " + e.message, "error");
      });
    }
    el("#reload").addEventListener("click", load);
    q.addEventListener("input", render);
    load();
  }

  // --- Zahlungsarten (shop_payment: Rechnung, Vorauskasse, Raten) ---
  // Built-in providers supply the behaviour; the objects decide which
  // methods are offered and to whom (all / one customer / one group).
  // Without any shop_payment objects the shop offers Rechnung to
  // everyone (legacy fallback in the bundle).
  var PAYMENT_PROVIDER_KINDS = [
    ["invoice", "Rechnung"],
    ["prepay", "Vorauskasse"],
    ["installment", "Ratenzahlung"]
  ];
  function paymentProviderLabel(key) {
    var label = key || "";
    PAYMENT_PROVIDER_KINDS.forEach(function (k) { if (k[0] === key) label = k[1]; });
    return label;
  }
  function initPayments() {
    var list = el("#list"), q = el("#q");
    var rows = [];
    var hasQ = !!q;
    function render() {
      var term = hasQ ? (q.value || "").toLowerCase() : "";
      var shown = rows.filter(function (r) {
        if (!term) return true;
        var d = r.data || {};
        return ((d.provider || "") + " " + (d.label || "") + " " + r.key).toLowerCase().indexOf(term) >= 0;
      });
      if (!rows.length) {
        list.innerHTML = '<p class="muted">Noch keine Zahlungsarten angelegt — ohne Einträge bietet der Shop <strong>Rechnung</strong> für alle an. Legen Sie unten z. B. Vorauskasse (alle) und Rechnung (nur Stammkunden) an.</p>';
        return;
      }
      if (!shown.length) {
        list.innerHTML = '<p class="muted">Keine Zahlungsarten gefunden.</p>';
        return;
      }
      var html = "<table><thead><tr><th>Zahlungsart</th><th>Anbieter</th><th>Gilt für</th>" +
        "<th>Hinweis</th><th>Aktiv</th><th></th></tr></thead><tbody>";
      shown.forEach(function (r) {
        var d = r.data || {};
        html += "<tr>" +
          "<td><strong>" + esc(d.label || paymentProviderLabel(d.provider)) + "</strong><br>" +
            '<span class="muted">' + esc(r.key) + "</span></td>" +
          "<td><code>" + esc(d.provider || "") + "</code></td>" +
          "<td>" + esc(targetLabel(d.target, d.customer_email, d.group)) + "</td>" +
          "<td>" + esc(d.note || "") + "</td>" +
          "<td>" + (d.active ? badge("aktiv", "pub") : badge("inaktiv", "draft")) + "</td>" +
          '<td>' + openObjectBtn(r.id, "Zahlungsart im Studio öffnen") + ' <button type="button" data-edit="' + r.id + '">Bearbeiten</button> ' +
            '<button type="button" data-del="' + r.id + '">Löschen</button></td>' +
          "</tr>";
      });
      html += "</tbody></table>";
      list.innerHTML = html;
      list.querySelectorAll("[data-edit]").forEach(function (btn) {
        btn.addEventListener("click", function () {
          var row = rows.filter(function (r) { return String(r.id) === btn.getAttribute("data-edit"); })[0];
          openEdit(row);
        });
      });
      list.querySelectorAll("[data-del]").forEach(function (btn) {
        btn.addEventListener("click", function () {
          var id = btn.getAttribute("data-del");
          var row = rows.filter(function (r) { return String(r.id) === id; })[0];
          if (!window.confirm("Zahlungsart «" + row.key + "» löschen?")) return;
          btn.disabled = true;
          deleteObject(id).then(function () {
            notice("Zahlungsart gelöscht.", "success");
            load();
          }).catch(function (e) {
            notice("Löschen fehlgeschlagen: " + e.message, "error");
            btn.disabled = false;
          });
        });
      });
    }
    function openEdit(row) {
      var d = row.data || {};
      openSettingsDialog({
        title: "Zahlungsart bearbeiten",
        meta: row.key,
        fields: [
          { name: "provider", label: "Anbieter", type: "select", options: PAYMENT_PROVIDER_KINDS, value: d.provider || "invoice" },
          { name: "label", label: "Anzeige-Label", value: d.label || "", hint: "Leer = Standard-Label des Anbieters." },
          { name: "note", label: "Hinweis (intern)", type: "textarea", rows: 2, value: d.note || "" },
          { name: "active", label: "Aktiv im Checkout", type: "checkbox", value: d.active }
        ].concat(targetFields(d)).concat([countryField(d)]),
        save: function (values) {
          return saveObject(row.id, values, "payment").then(function () {
            notice("Zahlungsart gespeichert.", "success");
          });
        }
      });
    }
    function openCreate() {
      openSettingsDialog({
        title: "Zahlungsart anlegen",
        meta: "Wird unveröffentlicht angelegt; aktiv wird sie über den Schalter. Gilt für »Nur ein Kunde«/»Gruppe« nur für diese Käufer.",
        fields: [
          { name: "key", label: "Schlüssel", value: "", hint: "z. B. vorauskasse-alle oder rechnung-stammkunden." },
          { name: "provider", label: "Anbieter", type: "select", options: PAYMENT_PROVIDER_KINDS, value: "prepay" },
          { name: "label", label: "Anzeige-Label", value: "" },
          { name: "note", label: "Hinweis (intern)", type: "textarea", rows: 2, value: "" },
          { name: "active", label: "Aktiv im Checkout", type: "checkbox", value: true }
        ].concat(targetFields({})).concat([countryField({})]),
        save: function (values) {
          var key = slugKey(values.key);
          delete values.key;
          return createRootObject("shop_payment", key, values).then(function () {
            notice("Zahlungsart «" + key + "» angelegt.", "success");
          });
        }
      });
    }
    function load() {
      clearNotice();
      list.textContent = "Lade Zahlungsarten …";
      gridAll("shop_payment").then(function (items) {
        rows = items;
        render();
      }).catch(function (e) {
        list.innerHTML = "";
        notice("Zahlungsarten konnten nicht geladen werden: " + e.message, "error");
      });
    }
    el("#reload").addEventListener("click", load);
    var createBtn = el("#create");
    if (createBtn) createBtn.addEventListener("click", openCreate);
    if (hasQ) q.addEventListener("input", render);
    bindSettingsDialog();
    dlgEditing = dlgEditing || {};
    dlgEditing.load = load;
    load();
  }

  // --- Währungen & Wechselkurse (shop_currency) ---
  function initCurrencies() {
    var list = el("#list"), q = el("#q");
    var rows = [];
    function render() {
      var term = (q.value || "").toLowerCase();
      var shown = rows.filter(function (r) {
        if (!term) return true;
        var d = r.data || {};
        return ((d.from || "") + " " + (d.to || "") + " " + r.key).toLowerCase().indexOf(term) >= 0;
      });
      if (!rows.length) {
        list.innerHTML = '<p class="muted">Noch keine Wechselkurse angelegt — Produkte ohne Preis in der gewählten Währung werden dann nicht angeboten. Legen Sie z. B. CHF→EUR an.</p>';
        return;
      }
      if (!shown.length) {
        list.innerHTML = '<p class="muted">Keine Wechselkurse gefunden.</p>';
        return;
      }
      var html = "<table><thead><tr><th>Kurs</th><th>Von</th><th>Nach</th><th>Rate</th><th></th></tr></thead><tbody>";
      shown.forEach(function (r) {
        var d = r.data || {};
        html += "<tr>" +
          "<td><strong>" + esc(r.key) + "</strong></td>" +
          "<td><code>" + esc(d.from || "") + "</code></td>" +
          "<td><code>" + esc(d.to || "") + "</code></td>" +
          "<td>" + esc(d.rate != null ? d.rate : "") + "</td>" +
          '<td>' + openObjectBtn(r.id, "Wechselkurs im Studio öffnen") + ' <button type="button" data-edit="' + r.id + '">Bearbeiten</button> ' +
            '<button type="button" data-del="' + r.id + '">Löschen</button></td>' +
          "</tr>";
      });
      html += "</tbody></table>";
      list.innerHTML = html;
      list.querySelectorAll("[data-edit]").forEach(function (btn) {
        btn.addEventListener("click", function () {
          var row = rows.filter(function (r) { return String(r.id) === btn.getAttribute("data-edit"); })[0];
          openEdit(row);
        });
      });
      list.querySelectorAll("[data-del]").forEach(function (btn) {
        btn.addEventListener("click", function () {
          var id = btn.getAttribute("data-del");
          var row = rows.filter(function (r) { return String(r.id) === id; })[0];
          if (!window.confirm("Wechselkurs «" + row.key + "» löschen?")) return;
          btn.disabled = true;
          deleteObject(id).then(function () {
            notice("Wechselkurs gelöscht.", "success");
            load();
          }).catch(function (e) {
            notice("Löschen fehlgeschlagen: " + e.message, "error");
            btn.disabled = false;
          });
        });
      });
    }
    function openEdit(row) {
      var d = row.data || {};
      openSettingsDialog({
        title: "Wechselkurs bearbeiten",
        meta: row.key,
        fields: [
          { name: "from", label: "Von (Währung)", value: d.from || "" },
          { name: "to", label: "Nach (Währung)", value: d.to || "" },
          { name: "rate", label: "Rate (Multiplikator)", value: d.rate, hint: "CHF→EUR 1.10 bedeutet: 1 CHF = 1.10 EUR.", parse: function (v) { return v === "" ? 0 : Number(v); } }
        ],
        save: function (values) {
          values.from = (values.from || "").toUpperCase();
          values.to = (values.to || "").toUpperCase();
          return saveObject(row.id, values, "currency").then(function () {
            notice("Wechselkurs gespeichert.", "success");
          });
        }
      });
    }
    function openCreate() {
      openSettingsDialog({
        title: "Wechselkurs anlegen",
        meta: "Wird unveröffentlicht angelegt — nur veröffentlichte Kurse wirken im Shop (↗-Icon → Veröffentlichen). Die Umkehrung wird automatisch abgeleitet.",
        fields: [
          { name: "key", label: "Schlüssel", value: "", hint: "z. B. chf-eur." },
          { name: "from", label: "Von (Währung)", value: "CHF" },
          { name: "to", label: "Nach (Währung)", value: "EUR" },
          { name: "rate", label: "Rate (Multiplikator)", value: 1.10, parse: function (v) { return v === "" ? 0 : Number(v); } }
        ],
        save: function (values) {
          var key = slugKey(values.key);
          delete values.key;
          values.from = (values.from || "").toUpperCase();
          values.to = (values.to || "").toUpperCase();
          return createRootObject("shop_currency", key, values).then(function () {
            notice("Wechselkurs «" + key + "» angelegt.", "success");
          });
        }
      });
    }
    function load() {
      clearNotice();
      list.textContent = "Lade Wechselkurse …";
      gridAll("shop_currency").then(function (items) {
        rows = items;
        render();
      }).catch(function (e) {
        list.innerHTML = "";
        notice("Wechselkurse konnten nicht geladen werden: " + e.message, "error");
      });
    }
    el("#reload").addEventListener("click", load);
    var createBtn = el("#create");
    if (createBtn) createBtn.addEventListener("click", openCreate);
    if (q) q.addEventListener("input", render);
    bindSettingsDialog();
    dlgEditing = dlgEditing || {};
    dlgEditing.load = load;
    load();
  }
  loadCSRF().then(function () {
    if (el("#published")) initProducts();
    if (el("#status")) {
      if (location.pathname.indexOf("reservations") >= 0) initReservations();
      else initOrders();
    }
    if (el("#settings-dialog")) {
      if (location.pathname.indexOf("/shipping") >= 0) initShipping();
      else if (location.pathname.indexOf("/discounts") >= 0) initDiscounts();
      else if (location.pathname.indexOf("/customers") >= 0) initCustomers();
      else if (location.pathname.indexOf("/payments") >= 0) initPayments();
      else if (location.pathname.indexOf("/currencies") >= 0) initCurrencies();
    }
    if (el("[data-redemptions]")) initRedemptions();
    if (location.pathname.indexOf("/payments") >= 0) initPayments();
  }).catch(function (e) {
    notice("Session konnte nicht geladen werden: " + e.message, "error");
  });
})();
