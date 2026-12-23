"use strict";
(function () {
  var CSRF = null;
  var API = "/admin/api/v1";

  // UI texts: English source -> language of the current user, rendered by
  // the layout into #shop-texts before this script.
  var TEXTS = (function () {
    try { return JSON.parse(document.getElementById("shop-texts").textContent) || {}; }
    catch (e) { return {}; }
  })();
  var LANG = document.documentElement.lang || "en";
  var shopCurrency = document.querySelector("[data-currency]").dataset.currency;
  var WEIGHT_EXAMPLE = '[{"max_weight_kg":1,"price":590}]';
  var LOCALE = LANG === "de" ? "de-CH" : LANG;
  // t translates an English text and fills its {name} placeholders.
  function t(text, vars) {
    var out = Object.prototype.hasOwnProperty.call(TEXTS, text) && TEXTS[text] ? TEXTS[text] : text;
    return out.replace(/\{(\w+)\}/g, function (match, name) {
      return vars && Object.prototype.hasOwnProperty.call(vars, name) ? String(vars[name]) : match;
    });
  }

  function el(sel) { return document.querySelector(sel); }
  function notice(msg, kind) {
    var n = el("#notice");
    n.hidden = false;
    n.className = "plugin-notice is-" + (kind || "info");
    n.textContent = msg;
  }
  // Asks in the dialog of the Studio (bridge action "confirm"). The Studio
  // shows this page in a frame that blocks window.confirm and window.prompt.
  function confirmDialog(message) {
    if (window.parent === window) return Promise.resolve(window.confirm(message));
    return new Promise(function (resolve) {
      var nonce = Date.now() + "-" + Math.random().toString(36).slice(2);
      function onReply(event) {
        var data = event.data;
        if (event.origin !== window.location.origin || event.source !== window.parent) return;
        if (!data || data["tonkago-bridge"] !== true || data.reply !== nonce) return;
        window.removeEventListener("message", onReply);
        if (!data.ok) notice(data.message || t("Please check the input."), "error");
        resolve(data.ok === true && data.payload === true);
      }
      window.addEventListener("message", onReply);
      window.parent.postMessage({
        "tonkago-bridge": true, version: 1, action: "confirm", nonce: nonce,
        payload: { message: message, danger: true }
      }, window.location.origin);
    });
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
        countryDisplayNames = new Intl.DisplayNames([LANG, "en"], { type: "region" });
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
    search.placeholder = t("Search country…");
    search.setAttribute("aria-label", t("Select country"));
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
        ph.textContent = t("Choose country");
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
        li.textContent = t("No countries found.");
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
    // Stored value: same wording as shop/address.go, not translated.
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
    textField(streetRow, "street", t("Street"), parts.street, true);
    textField(streetRow, "house_number", t("House number"), parts.house_number, false);
    textField(wrap, "postal_box", t("P.O. box (optional)"), parts.postal_box, true);
    var cityRow = row("address-row-city");
    textField(cityRow, "zip", t("Postcode"), parts.zip, false);
    textField(cityRow, "city", t("City"), parts.city, true);
    var countryLabel = document.createElement("label");
    countryLabel.className = "address-field";
    var countrySpan = document.createElement("span");
    countrySpan.textContent = t("Country");
    var countrySelect = document.createElement("select");
    countrySelect.name = prefix + "_country";
    countrySelect.className = "address-country-select";
    var empty = document.createElement("option");
    empty.value = "";
    empty.textContent = t("– please choose –");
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
      return countryName(a).localeCompare(countryName(b), LANG);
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
    input.placeholder = t("Price (cents)");
    input.setAttribute("aria-label", t("Price in cents"));
    input.value = price == null ? "" : String(price);
    input.addEventListener("input", syncHidden);
    var remove = document.createElement("button");
    remove.type = "button";
    remove.textContent = t("Remove");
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

  // titleLanguage picks the shown language of a localized title: the Studio
  // language, then English, then the first one with a text.
  function titleLanguage(title) {
    return [LANG, "en"].concat(Object.keys(title).sort()).filter(function (key) { return title[key]; })[0] || "";
  }
  function displayTitle(data, fallback) {
    var title = data && data.title;
    if (title && typeof title === "object") {
      var key = titleLanguage(title);
      return key ? String(title[key]) : fallback || "";
    }
    if (typeof title === "string" && title) return title;
    return fallback || "";
  }
  function money(cents, currency) {
    if (cents == null || cents === "") return "";
    var cur = currency || shopCurrency;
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
    return d.toLocaleString(LOCALE);
  }

  // Categories are relations to shop_category; older products hold keys.
  function categoryNames(items) {
    var names = {};
    items.forEach(function (c) { names[c.id] = displayTitle(c.data || {}, c.key); });
    return names;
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
  // Email, date and country fields refuse an empty text: leave it out.
  function filled(data) {
    var out = {};
    Object.keys(data).forEach(function (key) { if (data[key] !== "" && data[key] != null) out[key] = data[key]; });
    return out;
  }
  function saveObject(id, data, note) {
    return getObject(id).then(function (detail) {
      var obj = detail.object || detail;
      // The newest draft is the base, not the published state.
      var merged = filled(Object.assign({}, detail.working_data || obj.data || {}, data));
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

  // tableHead opens a table with escaped column titles.
  function tableHead(titles) {
    return "<table><thead><tr>" + titles.map(function (title) { return "<th>" + esc(title) + "</th>"; }).join("") +
      "</tr></thead><tbody>";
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
      '" title="' + esc(label || t("Open object in Studio")) +
      '" aria-label="' + esc(label || t("Open object in Studio")) + '">↗</a>';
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
  var TARGET_KINDS = [["all", t("All customers")], ["customer", t("One customer only")], ["group", t("One customer group only")]];
  function targetLabel(target, email, group) {
    if (target === "customer") return email ? t("Customer: {email}", { email: email }) : t("One customer only");
    if (target === "group") return group ? t("Group: {group}", { group: group }) : t("One customer group only");
    return t("All customers");
  }
  // Destination-country restriction (Stufe 4): optional ISO codes,
  // empty = everywhere. Shared by Versand (already had it) and
  // Zahlungsarten; products carry the same fields (countries +
  // visible_target) and are edited in the Studio object editor.
  function countryField(d) {
    var v = Array.isArray(d.countries) ? d.countries.join(", ")
      : (typeof d.countries === "string" ? d.countries : "");
    return { name: "countries", label: t("Destination countries (comma-separated, empty = all)"), value: v, hint: t("ISO codes, e.g. CH, DE, AT — also editable with the country selector in Studio."), parse: function (x) { return x.split(/[,\s]+/).filter(Boolean).map(function (c) { return c.toUpperCase(); }); } };
  }

  function targetFields(d) {
    return [
      { name: "target", label: t("Applies to"), type: "select", options: TARGET_KINDS, value: d.target || "all", hint: t("The checkout finds the customer or group by the e-mail address entered.") },
      { name: "customer_email", label: t("Customer e-mail (only for “One customer only”)"), value: d.customer_email || "" },
      { name: "group", label: t("Customer group (only for “One customer group only”)"), value: d.group || "", hint: t("Maintained in the group field of the customer object (shop_customer).") }
    ];
  }

  // One-line visibility summary for the products list (Stufe 4):
  // countries + customer/group target; "all" when unrestricted.
  function visibilityText(d) {
    var parts = [];
    var countries = Array.isArray(d.countries) ? d.countries.join(", ")
      : (typeof d.countries === "string" && d.countries ? d.countries : "");
    if (countries) parts.push(t("only {countries}", { countries: countries }));
    var target = d.visible_target || "all";
    if (target === "customer") parts.push(t("only customer {email}", { email: d.customer_email || "" }));
    else if (target === "group") parts.push(t("only group {group}", { group: d.group || "" }));
    return parts.length ? parts.join("; ") : t("all");
  }

  // Display names of the stored product types; other values show as stored.
  var PRODUCT_TYPES = { kauf: t("Purchase"), vermietung: t("Rental"), leistung: t("Service"), voucher: t("Gift voucher") };

  function initProducts() {
    var list = el("#list"), q = el("#q"), pub = el("#published");
    var rows = [], stock = {};
    function slugOf(row) { return String(row.path || "").replace(/^\/shop\//, ""); }
    // What is left after the orders; the product itself keeps its version.
    function stockEditor(row) {
      var level = stock[slugOf(row)];
      if (!level) return stockCell(row.data || {});
      if (!level.limited) return esc(t("Unlimited"));
      if (level.locations) return level.locations.map(function (place) {
        return '<div class="stock-place"><span>' + esc(place.title) + '</span> <button type="button" data-stock="' + row.id + '"' + (place.available <= 3 ? ' class="stock-low"' : "") + ' title="' + esc(t("Change the available quantity")) + '">' + esc(place.available) + "</button></div>";
      }).join("");
      return '<button type="button" data-stock="' + row.id + '"' + (level.available <= 3 ? ' class="stock-low"' : "") + ' title="' + esc(t("Change the available quantity")) + '">' + esc(level.available) + "</button>";
    }
    // One dialog for all locations; only changed numbers are saved.
    function changeStock(row) {
      var level = stock[slugOf(row)];
      var places = level.locations || [{ id: 0, title: t("Available quantity"), available: level.available }];
      openSettingsDialog({
        title: t("Stock"), meta: displayTitle(row.data, row.key),
        fields: places.map(function (place) {
          return { name: "place-" + place.id, label: place.title, type: "number", value: place.available, parse: function (text) {
            if (!/^\d{1,7}$/.test(text.trim())) throw new Error(t("Please check the input."));
            return Number(text);
          } };
        }),
        save: function (values) {
          return places.reduce(function (before, place) {
            var available = values["place-" + place.id];
            if (available === place.available) return before;
            return before.then(function () { return shopApi("stock", { product: slugOf(row), location: place.id, available: available }); });
          }, Promise.resolve()).then(load).then(function () { notice(t("Stock saved."), "success"); });
        }
      });
    }
    var categories = {};
    function categoryText(value) {
      if (!Array.isArray(value)) return listText(value);
      return value.map(function (c) { return c && typeof c === "object" ? categories[c.id] || c.id : c; }).join(", ");
    }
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
        list.innerHTML = '<p class="muted">' + esc(t("No products found.")) + "</p>";
        return;
      }
      var html = tableHead([t("Product"), t("Type"), t("Price"), t("Stock"), t("Visibility"), t("Categories"), t("Status"), ""]);
      shown.forEach(function (r) {
        var d = r.data || {};
        var price = money(d.price, d.currency);
        var eur = d.price_eur != null && d.price_eur !== ""
          ? "<br>" + money(d.price_eur, "EUR") : "";
        var slug = String(r.key || "").replace(/^\//, "");
        html += "<tr>" +
          "<td><strong>" + esc(displayTitle(d, r.key)) + "</strong><br>" +
            '<span class="muted">/' + esc(slug) + " &middot; " + esc(r.path || "") + "</span></td>" +
          "<td>" + esc(PRODUCT_TYPES[d.product_type || "kauf"] || d.product_type) + "</td>" +
          '<td class="nowrap">' + esc(price) + eur + "</td>" +
          '<td class="nowrap">' + stockEditor(r) + "</td>" +
          "<td>" + esc(visibilityText(d)) + "</td>" +
          "<td>" + esc(categoryText(d.categories)) + "</td>" +
          "<td>" + (r.published ? badge(t("published"), "pub") : badge(t("Draft"), "draft")) + "</td>" +
          '<td class="nowrap">' + openObjectBtn(r.id, t("Open product in Studio")) + ' <button type="button" data-pub="' + r.id + '">' +
            esc(r.published ? t("Unpublish") : t("Publish")) + "</button></td>" +
          "</tr>";
      });
      html += "</tbody></table>";
      list.innerHTML = html;
      list.querySelectorAll("[data-stock]").forEach(function (btn) {
        btn.addEventListener("click", function () {
          changeStock(rows.filter(function (r) { return String(r.id) === btn.getAttribute("data-stock"); })[0]);
        });
      });
      list.querySelectorAll("[data-pub]").forEach(function (btn) {
        btn.addEventListener("click", function () {
          var id = btn.getAttribute("data-pub");
          var row = rows.filter(function (r) { return String(r.id) === id; })[0];
          btn.disabled = true;
          publishAction(id, !row.published).then(function () {
            notice(row.published ? t("Product unpublished.") : t("Product published."), "success");
            load();
          }).catch(function (e) {
            notice(t("Could not change the publication status: {error}", { error: e.message }), "error");
            btn.disabled = false;
          });
        });
      });
    }
    function load() {
      clearNotice();
      list.textContent = t("Loading products…");
      return Promise.all([gridAll("shop_product"), shopApi("stock"), gridAll("shop_category")]).then(function (answers) {
        categories = categoryNames(answers[2]);
        rows = answers[0];
        stock = {};
        answers[1].stock.forEach(function (level) { stock[level.product] = level; });
        render();
      }).catch(function (e) {
        list.innerHTML = "";
        notice(t("Could not load products: {error}", { error: e.message }), "error");
      });
    }
    el("#reload").addEventListener("click", load);
    q.addEventListener("input", render);
    pub.addEventListener("change", render);
    bindSettingsDialog();
    load();
  }

  var ORDER_STATUSES = {
    requested: t("Requested"),
    confirmed: t("Confirmed"),
    paid: t("Paid"),
    shipped: t("Shipped"),
    cancelled: t("Canceled"),
    refunded: t("Refunded")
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
    if (!positions.length) return '<p class="muted">' + esc(t("No items.")) + "</p>";
    var html = tableHead([t("Product"), t("Quantity"), t("Unit price"), t("Amount")])
      .replace("<table>", '<table class="order-positions-table">');
    positions.forEach(function (pos) {
      var label = "<strong>" + esc(pos.title || pos.product) + "</strong>";
      if (pos.product && pos.title && pos.product !== pos.title) {
        label += ' <span class="muted">(' + esc(pos.product) + ")</span>";
      }
      html += "<tr><td>" + label +
        (pos.discounts ? '<br><em class="muted">' + esc(pos.discounts) + "</em>" : "") + "</td>" +
        "<td>" + esc(pos.quantity != null ? pos.quantity : "") + "</td>" +
        "<td>" + esc(money(pos.unit, d.currency)) + "</td>" +
        "<td>" + esc(money(pos.price, d.currency)) + "</td></tr>";
    });
    html += "</tbody>";
    var ship = d.shipping_price != null && d.shipping_price !== "" ? Number(d.shipping_price) : 0;
    if (!isNaN(ship) && ship > 0) {
      html += '<tfoot><tr><td colspan="3">' + esc(d.shipping_title || t("Shipping")) +
        (d.shipping_method ? ' <span class="muted">(' + esc(d.shipping_method) + ")</span>" : "") +
        "</td><td>" + esc(money(ship, d.currency)) + "</td></tr>";
    }
    var total = orderTotal(d);
    html += (ship > 0 ? "" : "<tfoot>") + '<tr><th colspan="3">' + esc(t("Total")) + "</th><th>" +
      esc(money(total.amount, d.currency)) + "</th></tr></tfoot></table>";
    return html;
  }

  var PAYMENT_STATES = { pending: t("Waiting for payment"), paid: t("Paid"), failed: t("Payment failed"), check: t("Please check: the payment does not match the order") };
  function initOrders() {
    var list = el("#list"), q = el("#q"), status = el("#status"), summary = el("#summary"), place = el("#location");
    var dlg = el("#order-dialog"), editing = null;
    var rows = [];

    var expanded = {};
    function render() {
      var term = (q.value || "").toLowerCase();
      var shown = rows.filter(function (r) {
        var d = r.data || {};
        if (status.value && normStatus(d) !== status.value) return false;
        if (place && place.value && String(d.location || "") !== place.value) return false;
        if (!term) return true;
        var hay = ((d.product || d.product_title || d.product_key || "") + " " + positionsSearchText(r) + " " +
          (d.name || d.customer_name || "") +
          " " + (d.email || d.customer_email || "") + " " + (d.number || "") + " " + (r.key || "")).toLowerCase();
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
        ? t("{count} order(s)", { count: rows.length }) + (parts.length ? " \u2014 " + parts.join(", ") : "")
        : "";
      if (!shown.length) {
        list.innerHTML = '<p class="muted">' + esc(t("No orders found.")) + "</p>";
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
              : esc(t("{count} items", { count: positions.length })))
          : esc(d.product || d.product_title || d.product_key || "");
        html += '<section class="order-group' + (isOpen ? " open" : "") + '">' +
          '<div class="order-group-head">' +
            '<button type="button" class="order-group-toggle" data-toggle="' + esc(r.id) + '" aria-expanded="' + isOpen + '">' +
              '<span class="order-group-caret">' + (isOpen ? "\u25BE" : "\u25B8") + "</span>" +
              '<span class="order-group-title"><strong>' + esc((r.data || {}).number || r.key) + "</strong></span>" +
            "</button>" +
            '<span class="order-group-customer">' + esc(d.name || d.customer_name || "") +
              '<br><span class="muted">' + esc(d.email || d.customer_email || "") + "</span></span>" +
            '<span class="order-group-main"><strong>' + esc(posLabel) + "</strong>" +
              '<br><span class="muted">' + esc(fmtDate(r.created_at || r.updated_at)) + (d.location_title ? " &middot; " + esc(d.location_title) : "") + "</span></span>" +
            '<span class="order-group-total">' + statusBadge(d.status) + (d.payment_state === "check" ? " " + badge(t("Check payment"), "draft") : "") +
              '<br><strong>' + esc(money(total.amount, d.currency)) + "</strong></span>" +
            '<span class="order-group-actions">' + openObjectBtn(r.id, t("Open order in Studio")) +
              ' <button type="button" data-edit="' + esc(r.id) + '">' + esc(t("Edit")) + "</button></span>" +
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
      el("#dlg-meta").textContent = row.path || row.key;
      var body = el("#dlg-body");
      var positions = orderPositions(d);
      var total = orderTotal(d);
      var defs = [
        [t("Customer"), d.name || d.customer_name || ""],
        [t("Email"), d.email || d.customer_email || ""],
        [t("Amount"), money(total.amount, d.currency)]
      ];
      if (d.location_title) defs.push([t("Location"), d.location_title]);
      if (d.discounts) defs.push([t("Discounts"), String(d.discounts)]);
      if (d.code) defs.push([t("Discount code"), d.code]);
      if (d.shipping_method) defs.push([t("Shipping method"), String(d.shipping_method)]);
      if (d.voucher_code) defs.push([t("Gift voucher"), d.voucher_code + " (" + money(d.voucher_amount, d.currency) + ")"]);
      if (d.payment_state) defs.push([t("Online payment"), PAYMENT_STATES[d.payment_state] || d.payment_state]);
      if (d.payment_note) defs.push([t("Payment"), String(d.payment_note)]);
      else if (d.payment) defs.push([t("Payment"), String(d.payment)]);
      if (d.billing_address) defs.push([t("Billing address"), String(d.billing_address)]);
      if (d.tracking_code) defs.push([t("Tracking code"), String(d.tracking_code)]);
      if (!positions.length) {
        defs.push([t("Product"), d.product || d.product_title || d.product_key || ""]);
        if (d.quantity != null) defs.push([t("Quantity"), String(d.quantity)]);
        if (d.unit_price != null && d.unit_price !== "") defs.push([t("Unit price"), money(d.unit_price, d.currency)]);
      }
      var html = "<dl>" + defs.map(function (p) {
        return "<dt>" + esc(p[0]) + "</dt><dd>" + esc(p[1]) + "</dd>";
      }).join("") + "</dl>";
      if (positions.length) {
        html += '<h3 class="order-dlg-positions-title">' + esc(t("Items ({count})", { count: positions.length })) + "</h3>" + positionsTableHtml(d);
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
          throw new Error(t("No e-mail document configured (TONKAGO_SHOP_ORDER_DOCUMENT_ID) or no customer e-mail on the order."));
        }
        return api("/documents/" + docID + "/email/send", {
          method: "POST", json: { test_to: to }
        });
      }).then(function () {
        notice(t("Tracking saved{code}. Check the e-mail in the Studio log.", { code: code ? " (" + code + ")" : "" }), "success");
        closeDialog();
        load();
      }).catch(function (e) {
        notice(t("Could not send tracking: {error}", { error: e.message }), "error");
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
        notice(t("Order {key} set to “{status}”.", { key: editing.key, status: ORDER_STATUSES[newStatus] || newStatus }), "success");
        closeDialog();
        load();
      }).catch(function (e) {
        notice(t("Saving failed: {error}", { error: e.message }), "error");
      }).then(function () { btn.disabled = false; });
    });

    function load() {
      clearNotice();
      list.textContent = t("Loading orders…");
      gridAll("shop_order").then(function (items) {
        rows = items;
        if (place) {
          // The orders name their locations, also those that are closed.
          var chosen = place.value, titles = {};
          rows.forEach(function (r) { if (r.data && r.data.location) titles[r.data.location] = r.data.location_title || r.data.location; });
          while (place.options.length > 1) place.remove(1);
          Object.keys(titles).sort(function (a, b) { return titles[a].localeCompare(titles[b]); }).forEach(function (id) { place.add(new Option(titles[id], id)); });
          place.value = titles[chosen] ? chosen : "";
        }
        render();
      }).catch(function (e) {
        list.innerHTML = "";
        notice(t("Could not load orders: {error}", { error: e.message }), "error");
      });
    }
    el("#reload").addEventListener("click", load);
    q.addEventListener("input", render);
    status.addEventListener("change", render);
    if (place) place.addEventListener("change", render);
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
      summary.textContent = rows.length ? t("{count} reservation(s)", { count: rows.length }) + (parts.length ? " \u2014 " + parts.join(", ") : "") : "";
      if (!shown.length) { list.innerHTML = '<p class="muted">' + esc(t("No reservations found.")) + "</p>"; return; }
      var html = tableHead([t("Reservation"), t("Customer"), t("Product"), t("Period"), t("Days"), t("Amount"), t("Status"), ""]);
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
          '<td class="nowrap">' + openObjectBtn(r.id, t("Open reservation in Studio")) + ' <button type="button" data-edit="' + r.id + '">' + esc(t("Edit")) + "</button></td>" +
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
      el("#dlg-meta").textContent = row.path || row.key;
      var defs = [
        [t("Customer"), d.name || ""],
        [t("Email"), d.email || ""],
        [t("Product"), d.title || d.product || ""],
        [t("From"), d.from_date || ""],
        [t("To"), d.to_date || ""],
        [t("Days"), d.days != null ? String(d.days) : ""],
        [t("Amount"), money(d.price, d.currency)]
      ];
      el("#dlg-body").innerHTML = "<dl>" + defs.map(function (p) {
        return "<dt>" + esc(p[0]) + "</dt><dd>" + esc(p[1]) + "</dd>";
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
        notice(t("The period is already booked: {key} ({from} – {to}).", { key: taken.key, from: taken.data.from_date, to: taken.data.to_date }), "error");
        return;
      }
      btn.disabled = true;
      saveObject(editing.id, { status: newStatus }, note).then(function () {
        notice(t("Reservation {key} set to “{status}”.", { key: editing.key, status: ORDER_STATUSES[newStatus] || newStatus }), "success");
        closeDialog();
        load();
      }).catch(function (e) {
        notice(t("Saving failed: {error}", { error: e.message }), "error");
      }).then(function () { btn.disabled = false; });
    });
    function load() {
      clearNotice();
      list.textContent = t("Loading reservations…");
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
          notice(t("Could not load reservations: {error}", { error: e.message }), "error");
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
        addBtn.textContent = t("Add country");
        addBtn.addEventListener("click", function () { host.appendChild(buildCountryRow("", "")); });
        input.appendChild(addBtn);
        var hidden = document.createElement("input");
        hidden.type = "hidden";
        hidden.name = f.name;
        hidden.className = "country-prices-hidden";
        input.appendChild(hidden);
      } else if (f.type === "address") {
        // Structured address group (street/house/P.O. box/zip/city/country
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
      // A field can refuse its value.
      Promise.resolve().then(function () { return dlgEditing.save(dialogFieldValues()); }).then(function () {
        closeSettingsDialog();
        if (typeof dlgEditing.load === "function") dlgEditing.load();
      }).catch(function (e) {
        notice(t("Saving failed: {error}", { error: e.message }), "error");
      }).then(function () { btn.disabled = false; });
    });
  }
  // The shop reads published settings only, so an active one is published.
  function goLive(id, data) {
    return data.active === false ? Promise.resolve() : publishAction(id, true);
  }
  function createLive(classKey, key, data) {
    return createEntry(classKey, key, data).then(function (answer) {
      return goLive((answer.object || answer).id, data);
    });
  }
  function saveLive(row, data, note) {
    return saveObject(row.id, data, note).then(function () { return goLive(row.id, data); });
  }
  function liveBadge(active, published) {
    if (!active) return badge(t("inactive"), "draft");
    return published ? badge(t("active"), "pub") : badge(t("Draft"), "draft");
  }
  // New entries go into the folder that the setup created for their class.
  // Without that folder they are placed at the tree root.
  var CLASS_FOLDERS = {
    shop_shipping: "/shop-versand", shop_discount: "/shop-rabatte", shop_payment: "/shop-zahlungsarten",
    shop_currency: "/shop-waehrungen", shop_tax: "/shop-steuern", shop_company: "/shop-firma", shop_location: "/shop-standorte", shop_voucher: "/shop-gutscheine"
  };
  function createEntry(classKey, key, data) {
    return api("/objects").then(function (roots) {
      var folder = roots.filter(function (row) { return row.path === CLASS_FOLDERS[classKey]; })[0];
      var body = { kind: "object", key: key, class: classKey, data: filled(data) };
      if (folder) body.parent_id = folder.id;
      return api("/objects", { method: "POST", json: body });
    });
  }
  // contentLanguage is the Studio language if content uses it, otherwise
  // the default language of the content.
  function contentLanguage() {
    return api("/languages").then(function (list) {
      var active = list.filter(function (row) { return row.Active; });
      var match = active.filter(function (row) { return row.Code === LANG; })[0] ||
        active.filter(function (row) { return row.IsDefault; })[0];
      return match ? match.Code : "en";
    });
  }
  // withTitle stores the edited text in one language of the localized title
  // and keeps the other languages.
  function withTitle(values, title, language) {
    var titles = Object.assign({}, title && typeof title === "object" ? title : {});
    titles[language] = values.title;
    return Object.assign({}, values, { title: titles });
  }
  // The shop reads max_weight_kg; max_weight is the name of older entries.
  function bandWeight(band) { return band.max_weight_kg != null ? band.max_weight_kg : band.max_weight; }
  function weightBands(text) {
    var bands = text && text.trim() ? JSON.parse(text) : [];
    if (!Array.isArray(bands) || bands.some(function (band) { return !band || !(bandWeight(band) > 0) || !(band.price >= 0); })) {
      throw new Error("weight bands");
    }
    return bands;
  }
  function checkWeightBands(values) {
    try { weightBands(values.weight_grid); } catch (e) {
      return Promise.reject(new Error(t("Weight bands need a list with max_weight_kg and price, for example {example}.", { example: WEIGHT_EXAMPLE })));
    }
    return Promise.resolve();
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
  }  // --- Shipping methods (shop_shipping) ---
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
        list.innerHTML = '<p class="muted">' + esc(t("No shipping methods found.")) + "</p>";
        return;
      }
      var html = tableHead([t("Shipping method"), t("Price"), t("Weight bands"), t("Destination countries"), t("Pickup"), t("Active"), ""]);
      shown.forEach(function (r) {
        var d = r.data || {};
        var grid = "";
        try {
          grid = weightBands(d.weight_grid).map(function (s) {
            return t("up to {weight} kg: {price}", { weight: bandWeight(s), price: money(s.price, d.currency) });
          }).join(", ");
        } catch (e) { grid = t("(invalid JSON)"); }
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
          "<td>" + esc(destinations || t("All countries")) + "</td>" +
          "<td>" + esc(d.pickup ? t("yes") : t("no")) + "</td>" +
          "<td>" + liveBadge(d.active, r.published) + "</td>" +
          '<td class="nowrap">' + openObjectBtn(r.id, t("Open shipping method in Studio")) + ' <button type="button" data-edit="' + r.id + '">' + esc(t("Edit")) + "</button> " +
            '<button type="button" data-del="' + r.id + '">' + esc(t("Delete")) + "</button></td>" +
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
        btn.addEventListener("click", async function () {
          var id = btn.getAttribute("data-del");
          var row = rows.filter(function (r) { return String(r.id) === id; })[0];
          if (!(await confirmDialog(t("Delete shipping method “{name}”?", { name: displayTitle(row.data, row.key) })))) return;
          btn.disabled = true;
          deleteObject(id).then(function () {
            notice(t("Shipping method deleted."), "success");
            load();
          }).catch(function (e) {
            notice(t("Deleting failed: {error}", { error: e.message }), "error");
            btn.disabled = false;
          });
        });
      });
    }
    function openEdit(row) {
      var d = row.data || {};
      openSettingsDialog({
        title: t("Edit shipping method"),
        meta: row.key,
        fields: [
          { name: "title", label: t("Title"), value: displayTitle(d, ""), hint: t("Shown at checkout.") },
          { name: "price", label: t("Base price (cents)"), type: "number", value: d.price, parse: function (v) { return v === "" ? 0 : Number(v); } },
          { name: "currency", label: t("Currency"), value: d.currency || shopCurrency },
          { name: "pickup", label: t("Pickup (no shipping)"), type: "checkbox", value: d.pickup },
          { name: "weight_grid", label: t("Weight bands (JSON)"), type: "textarea", rows: 3, value: d.weight_grid || "", placeholder: WEIGHT_EXAMPLE },
          { name: "countries", label: t("Destination countries (comma-separated, empty = all)"), value: Array.isArray(d.countries) ? d.countries.join(", ") : (d.countries || ""), hint: t("ISO codes, e.g. CH, DE, AT — also editable with the country selector in Studio."), parse: function (v) { return v.split(/[,\s]+/).filter(Boolean).map(function (c) { return c.toUpperCase(); }); } },
          { name: "country_prices", label: t("Prices per country"), type: "countryprices", value: typeof d.country_prices === "string" ? d.country_prices : JSON.stringify(d.country_prices || []), hint: t("Overrides the base price and weight bands for this destination country.") },
          { name: "active", label: t("Active at checkout"), type: "checkbox", value: d.active }
        ],
        save: function (values) {
          return checkWeightBands(values).then(function () {
            var shown = d.title && typeof d.title === "object" ? titleLanguage(d.title) : "";
            return shown || contentLanguage();
          }).then(function (language) {
            return saveLive(row, withTitle(values, d.title, language), "shipping");
          }).then(function () {
            notice(t("Shipping method saved."), "success");
          });
        }
      });
    }
    function openCreate() {
      openSettingsDialog({
        title: t("Add shipping method"),
        meta: t("An active entry applies in the shop as soon as you save it."),
        fields: [
          { name: "key", label: t("Key"), value: "", hint: t("Lower-case letters, digits and hyphens — e.g. shipping-standard.") },
          { name: "title", label: t("Title"), value: "" },
          { name: "price", label: t("Base price (cents)"), type: "number", value: 0, parse: function (v) { return v === "" ? 0 : Number(v); } },
          { name: "currency", label: t("Currency"), value: shopCurrency },
          { name: "pickup", label: t("Pickup (no shipping)"), type: "checkbox", value: false },
          { name: "weight_grid", label: t("Weight bands (JSON)"), type: "textarea", rows: 3, value: "", placeholder: WEIGHT_EXAMPLE },
          { name: "countries", label: t("Destination countries (comma-separated, empty = all)"), value: "", hint: t("ISO codes, e.g. CH, DE, AT."), parse: function (v) { return v.split(/[,\s]+/).filter(Boolean).map(function (c) { return c.toUpperCase(); }); } },
          { name: "country_prices", label: t("Prices per country"), type: "countryprices", value: "[]", hint: t("Overrides the base price and weight bands for this destination country.") },
          { name: "active", label: t("Active at checkout"), type: "checkbox", value: true }
        ],
        save: function (values) {
          var key = slugKey(values.key);
          delete values.key;
          return checkWeightBands(values).then(contentLanguage).then(function (language) {
            return createLive("shop_shipping", key, withTitle(values, null, language));
          }).then(function () {
            notice(t("Shipping method “{key}” created.", { key: key }), "success");
          });
        }
      });
    }
    function load() {
      clearNotice();
      list.textContent = t("Loading shipping methods…");
      gridAll("shop_shipping").then(function (items) {
        rows = items;
        render();
      }).catch(function (e) {
        list.innerHTML = "";
        notice(t("Could not load shipping methods: {error}", { error: e.message }), "error");
      });
    }
    el("#reload").addEventListener("click", load);
    el("#create").addEventListener("click", openCreate);
    q.addEventListener("input", render);
    bindSettingsDialog();
    dlgEditing = dlgEditing || {};
    dlgEditing.load = load;
    load();
  }  // --- Discounts (shop_discount) ---
  var DISCOUNT_KINDS = [["quantity", t("Quantity discount")], ["period", t("Period")], ["code", t("Discount code")]];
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
        list.innerHTML = '<p class="muted">' + esc(t("No discounts found.")) + "</p>";
        return;
      }
      var html = tableHead([t("Discount"), t("Kind"), t("Percent"), t("Minimum quantity"), t("Period"), t("Code"), t("Applies to"), t("Active"), ""]);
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
          "<td>" + liveBadge(d.active, r.published) + "</td>" +
          '<td class="nowrap">' + openObjectBtn(r.id, t("Open discount in Studio")) + ' <button type="button" data-edit="' + r.id + '">' + esc(t("Edit")) + "</button> " +
            '<button type="button" data-del="' + r.id + '">' + esc(t("Delete")) + "</button></td>" +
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
        btn.addEventListener("click", async function () {
          var id = btn.getAttribute("data-del");
          var row = rows.filter(function (r) { return String(r.id) === id; })[0];
          if (!(await confirmDialog(t("Delete discount “{name}”?", { name: row.key })))) return;
          btn.disabled = true;
          deleteObject(id).then(function () {
            notice(t("Discount deleted."), "success");
            load();
          }).catch(function (e) {
            notice(t("Deleting failed: {error}", { error: e.message }), "error");
            btn.disabled = false;
          });
        });
      });
    }
    function openEdit(row) {
      var d = row.data || {};
      openSettingsDialog({
        title: t("Edit discount"),
        meta: row.key,
        fields: [
          { name: "kind", label: t("Kind"), type: "select", options: DISCOUNT_KINDS, value: d.kind || "quantity" },
          { name: "percent", label: t("Percent (1-100)"), type: "number", value: d.percent, parse: function (v) { return v === "" ? 0 : Number(v); } },
          { name: "min_quantity", label: t("Minimum quantity"), type: "number", value: d.min_quantity, parse: function (v) { return v === "" ? 1 : Number(v); } },
          { name: "valid_from", label: t("Valid from"), type: "date", value: d.valid_from },
          { name: "valid_to", label: t("Valid until"), type: "date", value: d.valid_to },
          { name: "code", label: t("Discount code"), value: d.code },
          { name: "active", label: t("Active"), type: "checkbox", value: d.active }
        ].concat(targetFields(d)),
        save: function (values) {
          return saveLive(row, values, "discount").then(function () {
            notice(t("Discount saved."), "success");
          });
        }
      });
    }
    function openCreate() {
      openSettingsDialog({
        title: t("Add discount"),
        meta: t("An active entry applies in the shop as soon as you save it."),
        fields: [
          { name: "key", label: t("Key"), value: "", hint: t("e.g. discount-christmas.") },
          { name: "kind", label: t("Kind"), type: "select", options: DISCOUNT_KINDS, value: "quantity" },
          { name: "percent", label: t("Percent (1-100)"), type: "number", value: 10, parse: function (v) { return v === "" ? 0 : Number(v); } },
          { name: "min_quantity", label: t("Minimum quantity"), type: "number", value: 1, parse: function (v) { return v === "" ? 1 : Number(v); } },
          { name: "valid_from", label: t("Valid from"), type: "date", value: "" },
          { name: "valid_to", label: t("Valid until"), type: "date", value: "" },
          { name: "code", label: t("Discount code"), value: "" },
          { name: "active", label: t("Active"), type: "checkbox", value: true }
        ].concat(targetFields({})),
        save: function (values) {
          var key = slugKey(values.key);
          delete values.key;
          return createLive("shop_discount", key, values).then(function () {
            notice(t("Discount “{key}” created.", { key: key }), "success");
          });
        }
      });
    }
    function load() {
      clearNotice();
      list.textContent = t("Loading discounts…");
      gridAll("shop_discount").then(function (items) {
        rows = items;
        render();
      }).catch(function (e) {
        list.innerHTML = "";
        notice(t("Could not load discounts: {error}", { error: e.message }), "error");
      });
    }
    el("#reload").addEventListener("click", load);
    el("#create").addEventListener("click", openCreate);
    q.addEventListener("input", render);
    bindSettingsDialog();
    dlgEditing = dlgEditing || {};
    dlgEditing.load = load;
    load();
  }  // --- Customers (shop_customer) ---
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
      summary.textContent = rows.length ? t("{count} customer(s)", { count: rows.length }) : "";
      if (!shown.length) {
        list.innerHTML = '<p class="muted">' + esc(t("No customers found.")) + "</p>";
        return;
      }
      var html = tableHead([t("Customer"), t("Email"), t("Group"), t("Address"), t("Billing address"), ""]);
      shown.forEach(function (r) {
        var d = r.data || {};
        html += "<tr>" +
          "<td><strong>" + esc(d.name || "") + "</strong><br><span class=\"muted\">" + esc(r.key) + "</span></td>" +
          "<td>" + esc(d.email || "") + "</td>" +
          "<td>" + esc(d.group || "") + "</td>" +
          "<td>" + esc(String(d.address || "").replace(/\n/g, " \u00b7 ")) + "</td>" +
          "<td>" + esc(String(d.billing_address || "").replace(/\n/g, " \u00b7 ")) + "</td>" +
          '<td class="nowrap">' + openObjectBtn(r.id, t("Open customer in Studio")) + ' <button type="button" data-edit="' + r.id + '">' + esc(t("Edit")) + "</button></td>" +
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
        title: t("Edit customer"),
        meta: row.key,
        fields: [
          { name: "name", label: t("Name"), value: d.name || "" },
          { name: "email", label: t("Email"), type: "email", value: d.email || "" },
          { name: "address", label: t("Shipping address"), type: "address", prefix: "address", value: d },
          { name: "billing_address", label: t("Billing address"), type: "address", prefix: "billing", value: d },
          { name: "group", label: t("Customer group"), value: d.group || "", hint: t("e.g. regulars — discounts and payment methods can target the group.") }
        ],
        save: function (values) {
          return saveObject(row.id, values, "customer").then(function () {
            notice(t("Customer saved."), "success");
          });
        }
      });
    }
    function load() {
      clearNotice();
      list.textContent = t("Loading customers…");
      gridAll("shop_customer").then(function (items) {
        rows = items;
        render();
      }).catch(function (e) {
        list.innerHTML = "";
        notice(t("Could not load customers: {error}", { error: e.message }), "error");
      });
    }
    el("#reload").addEventListener("click", load);
    q.addEventListener("input", render);
    bindSettingsDialog();
    dlgEditing = dlgEditing || {};
    dlgEditing.load = load;
    load();
  }

  // --- Redemptions (shopredemption, read-only) ---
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
      summary.textContent = rows.length ? t("{count} redemption(s)", { count: rows.length }) : "";
      if (!shown.length) {
        list.innerHTML = '<p class="muted">' + esc(t("No redemptions found.")) + "</p>";
        return;
      }
      var html = tableHead([t("Code"), t("Order"), t("Email"), t("Amount"), t("Time"), ""]);
      shown.forEach(function (r) {
        var d = r.data || {};
        html += "<tr>" +
          "<td><strong>" + esc(d.code || "") + "</strong></td>" +
          "<td>" + esc(d.order || "") + "</td>" +
          "<td>" + esc(d.email || "") + "</td>" +
          "<td>" + esc(d.amount || "") + "</td>" +
          "<td>" + esc(fmtDate(r.created_at || r.updated_at)) + "</td>" +
          "<td>" + openObjectBtn(r.id, t("Open redemption in Studio")) + "</td>" +
          "</tr>";
      });
      html += "</tbody></table>";
      list.innerHTML = html;
    }
    function load() {
      clearNotice();
      list.textContent = t("Loading redemptions…");
      gridAll("shopredemption").then(function (items) {
        rows = items;
        render();
      }).catch(function (e) {
        list.innerHTML = "";
        notice(t("Could not load redemptions: {error}", { error: e.message }), "error");
      });
    }
    el("#reload").addEventListener("click", load);
    q.addEventListener("input", render);
    load();
  }

  // --- Payment methods (shop_payment: invoice, prepayment, instalments) ---
  // Built-in providers supply the behaviour; the objects decide which
  // methods are offered and to whom (all / one customer / one group).
  // Without any shop_payment objects the shop offers invoice to
  // everyone (legacy fallback in the bundle).
  var PAYMENT_PROVIDER_KINDS = [
    ["invoice", t("Invoice")],
    ["prepay", t("Prepayment")],
    ["installment", t("Payment in instalments")],
    ["pickup", t("Payment on pickup")],
    ["card", t("Credit or debit card")],
    ["twint", t("TWINT")]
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
        list.innerHTML = '<p class="muted">' +
          esc(t("No payment methods yet — without entries the shop offers {invoice} to everyone. Add e.g. prepayment (all) and invoice (regular customers only)."))
            .replace("{invoice}", function () { return "<strong>" + esc(t("Invoice")) + "</strong>"; }) + "</p>";
        return;
      }
      if (!shown.length) {
        list.innerHTML = '<p class="muted">' + esc(t("No payment methods found.")) + "</p>";
        return;
      }
      var html = tableHead([t("Payment method"), t("Provider"), t("Applies to"), t("Note"), t("Active"), ""]);
      shown.forEach(function (r) {
        var d = r.data || {};
        html += "<tr>" +
          "<td><strong>" + esc(d.label || paymentProviderLabel(d.provider)) + "</strong><br>" +
            '<span class="muted">' + esc(r.key) + "</span></td>" +
          "<td><code>" + esc(d.provider || "") + "</code></td>" +
          "<td>" + esc(targetLabel(d.target, d.customer_email, d.group)) + "</td>" +
          "<td>" + esc(d.note || "") + "</td>" +
          "<td>" + liveBadge(d.active, r.published) + "</td>" +
          '<td class="nowrap">' + openObjectBtn(r.id, t("Open payment method in Studio")) + ' <button type="button" data-edit="' + r.id + '">' + esc(t("Edit")) + "</button> " +
            '<button type="button" data-del="' + r.id + '">' + esc(t("Delete")) + "</button></td>" +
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
        btn.addEventListener("click", async function () {
          var id = btn.getAttribute("data-del");
          var row = rows.filter(function (r) { return String(r.id) === id; })[0];
          if (!(await confirmDialog(t("Delete payment method “{name}”?", { name: row.key })))) return;
          btn.disabled = true;
          deleteObject(id).then(function () {
            notice(t("Payment method deleted."), "success");
            load();
          }).catch(function (e) {
            notice(t("Deleting failed: {error}", { error: e.message }), "error");
            btn.disabled = false;
          });
        });
      });
    }
    function openEdit(row) {
      var d = row.data || {};
      openSettingsDialog({
        title: t("Edit payment method"),
        meta: row.key,
        fields: [
          { name: "provider", label: t("Provider"), type: "select", options: PAYMENT_PROVIDER_KINDS, value: d.provider || "invoice" },
          { name: "label", label: t("Display label"), value: d.label || "", hint: t("Empty = default label of the provider.") },
          { name: "note", label: t("Note (internal)"), type: "textarea", rows: 2, value: d.note || "" },
          { name: "active", label: t("Active at checkout"), type: "checkbox", value: d.active }
        ].concat(targetFields(d)).concat([countryField(d)]),
        save: function (values) {
          return saveLive(row, values, "payment").then(function () {
            notice(t("Payment method saved."), "success");
          });
        }
      });
    }
    function openCreate() {
      openSettingsDialog({
        title: t("Add payment method"),
        meta: t("An active entry applies in the shop as soon as you save it. With “One customer only” or “One customer group only” it applies to these buyers only."),
        fields: [
          { name: "key", label: t("Key"), value: "", hint: t("e.g. prepayment-all or invoice-regulars.") },
          { name: "provider", label: t("Provider"), type: "select", options: PAYMENT_PROVIDER_KINDS, value: "prepay" },
          { name: "label", label: t("Display label"), value: "" },
          { name: "note", label: t("Note (internal)"), type: "textarea", rows: 2, value: "" },
          { name: "active", label: t("Active at checkout"), type: "checkbox", value: true }
        ].concat(targetFields({})).concat([countryField({})]),
        save: function (values) {
          var key = slugKey(values.key);
          delete values.key;
          return createLive("shop_payment", key, values).then(function () {
            notice(t("Payment method “{key}” created.", { key: key }), "success");
          });
        }
      });
    }
    function load() {
      clearNotice();
      list.textContent = t("Loading payment methods…");
      gridAll("shop_payment").then(function (items) {
        rows = items;
        render();
      }).catch(function (e) {
        list.innerHTML = "";
        notice(t("Could not load payment methods: {error}", { error: e.message }), "error");
      });
    }
    el("#reload").addEventListener("click", load);
    var createBtn = el("#create");
    if (createBtn) createBtn.addEventListener("click", openCreate);
    if (hasQ) q.addEventListener("input", render);
    bindSettingsDialog();
    dlgEditing = dlgEditing || {};
    dlgEditing.load = load;
    shopApi("gateways").then(function (answer) {
      answer.methods.forEach(function (method) {
        var known = PAYMENT_PROVIDER_KINDS.some(function (kind) { return kind[0] === method.key; });
        if (!known) PAYMENT_PROVIDER_KINDS.push([method.key, method.label]);
      });
      var names = answer.methods.map(function (method) { return paymentProviderLabel(method.key); });
      el("#gateways").textContent = names.length ? t("Connected: {names}.", { names: names.join(", ") }) : t("No payment service is connected.");
    }).catch(function () { /* the list works without it */ }).then(load);
  }

  // --- Currencies and exchange rates (shop_currency) ---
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
        list.innerHTML = '<p class="muted">' + esc(t("No exchange rates yet — products without a price in the chosen currency are not offered. Add e.g. CHF→EUR.")) + "</p>";
        return;
      }
      if (!shown.length) {
        list.innerHTML = '<p class="muted">' + esc(t("No exchange rates found.")) + "</p>";
        return;
      }
      var html = tableHead([t("Exchange rate"), t("From"), t("To"), t("Rate"), ""]);
      shown.forEach(function (r) {
        var d = r.data || {};
        html += "<tr>" +
          "<td><strong>" + esc(r.key) + "</strong></td>" +
          "<td><code>" + esc(d.from || "") + "</code></td>" +
          "<td><code>" + esc(d.to || "") + "</code></td>" +
          "<td>" + esc(d.rate != null ? d.rate : "") + "</td>" +
          '<td class="nowrap">' + openObjectBtn(r.id, t("Open exchange rate in Studio")) + ' <button type="button" data-edit="' + r.id + '">' + esc(t("Edit")) + "</button> " +
            '<button type="button" data-del="' + r.id + '">' + esc(t("Delete")) + "</button></td>" +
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
        btn.addEventListener("click", async function () {
          var id = btn.getAttribute("data-del");
          var row = rows.filter(function (r) { return String(r.id) === id; })[0];
          if (!(await confirmDialog(t("Delete exchange rate “{name}”?", { name: row.key })))) return;
          btn.disabled = true;
          deleteObject(id).then(function () {
            notice(t("Exchange rate deleted."), "success");
            load();
          }).catch(function (e) {
            notice(t("Deleting failed: {error}", { error: e.message }), "error");
            btn.disabled = false;
          });
        });
      });
    }
    function openEdit(row) {
      var d = row.data || {};
      openSettingsDialog({
        title: t("Edit exchange rate"),
        meta: row.key,
        fields: [
          { name: "from", label: t("From (currency)"), value: d.from || "" },
          { name: "to", label: t("To (currency)"), value: d.to || "" },
          { name: "rate", label: t("Rate (multiplier)"), value: d.rate, hint: t("CHF→EUR 1.10 means: 1 CHF = 1.10 EUR."), parse: function (v) { return v === "" ? 0 : Number(v); } }
        ],
        save: function (values) {
          values.from = (values.from || "").toUpperCase();
          values.to = (values.to || "").toUpperCase();
          return saveLive(row, values, "currency").then(function () {
            notice(t("Exchange rate saved."), "success");
          });
        }
      });
    }
    function openCreate() {
      openSettingsDialog({
        title: t("Add exchange rate"),
        meta: t("The rate applies in the shop as soon as you save it. The inverse rate is derived automatically."),
        fields: [
          { name: "key", label: t("Key"), value: "", hint: t("e.g. chf-eur.") },
          { name: "from", label: t("From (currency)"), value: shopCurrency },
          { name: "to", label: t("To (currency)"), value: "EUR" },
          { name: "rate", label: t("Rate (multiplier)"), value: 1.10, parse: function (v) { return v === "" ? 0 : Number(v); } }
        ],
        save: function (values) {
          var key = slugKey(values.key);
          delete values.key;
          values.from = (values.from || "").toUpperCase();
          values.to = (values.to || "").toUpperCase();
          return createLive("shop_currency", key, values).then(function () {
            notice(t("Exchange rate “{key}” created.", { key: key }), "success");
          });
        }
      });
    }
    function load() {
      clearNotice();
      list.textContent = t("Loading exchange rates…");
      gridAll("shop_currency").then(function (items) {
        rows = items;
        render();
      }).catch(function (e) {
        list.innerHTML = "";
        notice(t("Could not load exchange rates: {error}", { error: e.message }), "error");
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
  // --- Bundle endpoints (admin_api.go) ---
  var SHOP_API = "/admin/plugins/shop/api/";
  function shopApi(name, body) {
    var options = { credentials: "same-origin", headers: { "X-Requested-With": "XMLHttpRequest" } };
    if (body) {
      options.method = "POST";
      options.headers["Content-Type"] = "application/json";
      options.headers["X-CSRF-Token"] = CSRF;
      options.body = JSON.stringify(body);
    }
    return fetch(SHOP_API + name, options).then(function (response) {
      return response.json().catch(function () { return {}; }).then(function (answer) {
        if (!response.ok) throw new Error((answer.error && answer.error.message) || String(response.status));
        return answer;
      });
    });
  }

  function initOverview() {
    shopApi("summary").then(function (s) {
      el("#figures").innerHTML = [
        [t("Orders to process"), s.open_orders],
        [t("Orders in 30 days"), s.orders_30],
        [t("Revenue in 30 days"), s.revenue_30.join(" · ") || "–"]
      ].map(function (figure) { return "<div><dt>" + esc(figure[0]) + "</dt><dd>" + esc(figure[1]) + "</dd></div>"; }).join("");
      el("#latest").innerHTML = s.latest.length ? tableHead([t("Order"), t("Name"), t("Total"), t("Status")]) + s.latest.map(function (o) {
        return '<tr><td><a href="/admin/plugins/shop/orders/' + Number(o.id) + '">' + esc(o.number) + "</a></td><td>" + esc(o.name) + "</td><td>" + esc(o.total) + "</td><td>" + statusBadge(o.status) + "</td></tr>";
      }).join("") + "</tbody></table>" : '<p class="muted">' + esc(t("No orders yet.")) + "</p>";
      if (el("#low-stock")) el("#low-stock").innerHTML = s.low_stock.length ? tableHead([t("Product"), t("Available")]) + s.low_stock.map(function (p) {
        return "<tr><td>" + esc(p.title) + '</td><td class="stock-low">' + esc(p.available) + "</td></tr>";
      }).join("") + "</tbody></table>" : '<p class="muted">' + esc(t("All products are in stock.")) + "</p>";
    }).catch(function (e) {
      el("#figures").textContent = "";
      notice(t("Could not load the overview: {error}", { error: e.message }), "error");
    });
  }

  // Switches for the parts of the shop. The page loads again after saving,
  // because the tabs change with it.
  function initFeatures() {
    var list = el("#feature-list"), save = el("#features-save"), rows = [];
    function boxes() { return Array.prototype.slice.call(list.querySelectorAll("input")); }
    function show(answer) {
      rows = answer.features;
      list.innerHTML = rows.map(function (f) {
        return '<label class="shop-feature"><input type="checkbox" role="switch" name="' + esc(f.key) + '"' + (f.enabled ? " checked" : "") + '><span class="material-symbol" aria-hidden="true">' + esc(f.icon) + "</span><span><strong>" + esc(f.label) + '</strong><span class="muted">' + esc(f.hint) + "</span></span></label>";
      }).join("");
      save.disabled = false;
    }
    document.querySelectorAll("[data-preset]").forEach(function (btn) {
      btn.addEventListener("click", function () {
        var preset = btn.getAttribute("data-preset");
        boxes().forEach(function (box, i) { box.checked = preset === "all" || rows[i][preset]; });
        notice(t("Not saved yet. Check the selection and choose Save."), "info");
      });
    });
    el("#features").addEventListener("submit", function (event) {
      event.preventDefault();
      var states = {};
      boxes().forEach(function (box) { states[box.name] = box.checked; });
      save.disabled = true;
      shopApi("features", { features: states }).then(function () {
        location.hash = "saved";
        location.reload();
      }).catch(function (e) {
        save.disabled = false;
        notice(t("Saving failed: {error}", { error: e.message }), "error");
      });
    });
    shopApi("features").then(function (answer) {
      show(answer);
      if (location.hash === "#saved") {
        history.replaceState(null, "", location.pathname);
        notice(t("Saved."), "success");
      }
    }).catch(function (e) {
      list.textContent = "";
      notice(e.message, "error");
    });
  }

  function initSetup() {
    var install = el("#setup-install"), remove = el("#setup-remove");
    function show(status) {
      var objects = Object.keys(status.objects).reduce(function (sum, key) { return sum + status.objects[key]; }, 0);
      var state = status.installed
        ? badge(status.missing_classes.length ? t("Incomplete") : t("Classes installed"), status.missing_classes.length ? "draft" : "pub")
        : badge(t("Not installed"), "draft");
      var html = '<div class="shop-setup-summary" role="status">' + state +
        '<span class="shop-setup-count"><span class="material-symbol" aria-hidden="true">category</span>' +
        esc(t("{count} shop objects stored.", { count: objects })) + '</span></div><div class="shop-setup-pages">';
      html += tableHead([t("Page")].concat(status.languages.map(function (l) { return l.name + " (" + (l.root || "–") + ")"; })));
      var pages = 0;
      ((status.languages[0] || {}).pages || []).forEach(function (page, index) {
        html += "<tr><td>" + esc(page.name) + "</td>" + status.languages.map(function (l) {
          var p = l.pages[index];
          if (!p.id) return '<td class="muted">' + esc(t("missing")) + "</td>";
          pages++;
          return "<td><code>" + esc(p.path) + "</code> " + (p.published ? "" : badge(t("Draft"), "draft")) + "</td>";
        }).join("") + "</tr>";
      });
      html += "</tbody></table></div>";
      el("#setup-status").innerHTML = html;
      install.disabled = false;
      remove.hidden = !pages;
    }
    function run(body, message) {
      var buttons = document.querySelectorAll("#setup button");
      buttons.forEach(function (b) { b.disabled = true; });
      notice(t("Please wait…"), "info");
      return shopApi("setup", body).then(function (status) {
        show(status);
        notice(message, "success");
      }).catch(function (e) { notice(e.message, "error"); }).then(function () {
        buttons.forEach(function (b) { b.disabled = false; });
      });
    }
    install.addEventListener("click", function () { run({ action: "install" }, t("The shop is installed.")); });
    el("#setup-pages").addEventListener("click", async function () {
      if (await confirmDialog(t("Delete all shop pages and mail documents?"))) run({ action: "remove-pages" }, t("The shop pages are removed."));
    });
    shopApi("setup").then(show).catch(function (e) {
      el("#setup-status").textContent = "";
      notice(e.message, "error");
    });
  }

  function initTaxes() {
    var list = el("#list"), rows = [];
    var CATEGORIES = { standard: t("Standard rate"), reduced: t("Reduced rate") };
    function fields(d, create) {
      var out = create ? [{ name: "key", label: t("Key"), value: "", hint: t("e.g. de-standard.") }] : [];
      return out.concat([
        { name: "title", label: t("Title"), value: d.title || "" },
        { name: "rate", label: t("Rate in percent"), value: d.rate, parse: function (v) { return v === "" ? 0 : Number(v); } },
        { name: "category", label: t("Tax"), type: "select", value: d.category || "standard", options: Object.keys(CATEGORIES).map(function (key) { return [key, CATEGORIES[key]]; }) },
        countryField(d),
        { name: "active", label: t("Active"), type: "checkbox", value: d.active !== false }
      ]);
    }
    function render() {
      if (!rows.length) {
        list.innerHTML = '<p class="muted">' + esc(t("No tax rates yet. The shop shows no tax.")) + "</p>";
        return;
      }
      list.innerHTML = tableHead([t("Title"), t("Rate in percent"), t("Tax"), t("Countries"), t("Status"), ""]) + rows.map(function (r) {
        var d = r.data || {};
        return "<tr><td><strong>" + esc(displayTitle(d, r.key)) + "</strong></td><td>" + esc(d.rate) + "</td><td>" + esc(CATEGORIES[d.category] || d.category || "") + "</td><td>" + esc(listText(d.countries) || t("All")) + "</td><td>" +
          liveBadge(d.active !== false, r.published) + '</td><td class="nowrap">' + openObjectBtn(r.id, t("Open in Studio")) +
          ' <button type="button" data-edit="' + r.id + '">' + esc(t("Edit")) + '</button> <button type="button" data-del="' + r.id + '">' + esc(t("Delete")) + "</button></td></tr>";
      }).join("") + "</tbody></table>";
      function rowOf(id) { return rows.filter(function (r) { return String(r.id) === id; })[0]; }
      list.querySelectorAll("[data-edit]").forEach(function (btn) {
        btn.addEventListener("click", function () {
          var row = rowOf(btn.getAttribute("data-edit"));
          openSettingsDialog({ title: t("Edit tax rate"), meta: row.key, fields: fields(row.data || {}), save: function (values) {
            return saveLive(row, values, "tax").then(function () { notice(t("Tax rate saved."), "success"); });
          } });
        });
      });
      list.querySelectorAll("[data-del]").forEach(function (btn) {
        btn.addEventListener("click", async function () {
          var row = rowOf(btn.getAttribute("data-del"));
          if (!(await confirmDialog(t("Delete tax rate “{name}”?", { name: displayTitle(row.data, row.key) })))) return;
          deleteObject(row.id).then(load).catch(function (e) { notice(t("Deleting failed: {error}", { error: e.message }), "error"); });
        });
      });
    }
    function load() {
      clearNotice();
      gridAll("shop_tax").then(function (items) { rows = items; render(); }).catch(function (e) {
        list.innerHTML = "";
        notice(t("Could not load tax rates: {error}", { error: e.message }), "error");
      });
    }
    el("#create").addEventListener("click", function () {
      openSettingsDialog({ title: t("Add tax rate"), meta: t("An active entry applies in the shop as soon as you save it."), fields: fields({}, true), save: function (values) {
        var key = slugKey(values.key || values.title);
        delete values.key;
        return createLive("shop_tax", key, values).then(function () { notice(t("Tax rate created."), "success"); });
      } });
    });
    el("#reload").addEventListener("click", load);
    bindSettingsDialog();
    dlgEditing = dlgEditing || {};
    dlgEditing.load = load;
    load();
  }

  // --- Simple lists: company, gift vouchers, returns, reviews ---
  // options: cls, columns (title -> html of a row), fields(data), create,
  // publish (saving also publishes), actions(row) -> [label, run].
  function initSimple(options) {
    var list = el("#list"), rows = [];
    function rowOf(btn, name) { return rows.filter(function (r) { return String(r.id) === btn.getAttribute(name); })[0]; }
    function failed(e) { notice(t("Saving failed: {error}", { error: e.message }), "error"); }
    function saved() { notice(t("Saved."), "success"); }
    function render() {
      if (!rows.length) {
        list.innerHTML = '<p class="muted">' + esc(options.empty) + "</p>";
        return;
      }
      var titles = Object.keys(options.columns);
      list.innerHTML = tableHead(titles.concat([""])) + rows.map(function (r) {
        return "<tr>" + titles.map(function (title) { return "<td>" + options.columns[title](r.data || {}, r) + "</td>"; }).join("") + '<td class="nowrap">' + openObjectBtn(r.id, t("Open in Studio")) +
          (options.actions ? options.actions(r).map(function (action, i) { return ' <button type="button" data-action="' + r.id + '" data-index="' + i + '">' + esc(action[0]) + "</button>"; }).join("") : "") +
          (options.fields ? ' <button type="button" data-edit="' + r.id + '">' + esc(t("Edit")) + "</button>" : "") +
          ' <button type="button" data-del="' + r.id + '">' + esc(t("Delete")) + "</button></td></tr>";
      }).join("") + "</tbody></table>";
      list.querySelectorAll("[data-action]").forEach(function (btn) {
        btn.addEventListener("click", function () {
          btn.disabled = true;
          options.actions(rowOf(btn, "data-action"))[Number(btn.getAttribute("data-index"))][1]().then(function () { saved(); load(true); }).catch(function (e) { failed(e); btn.disabled = false; });
        });
      });
      list.querySelectorAll("[data-edit]").forEach(function (btn) {
        btn.addEventListener("click", function () {
          var row = rowOf(btn, "data-edit");
          openSettingsDialog({ title: options.title, meta: row.key, fields: options.fields(row.data || {}), save: function (values) {
            if (options.clean) options.clean(values);
            return saveObject(row.id, values, null).then(function () { return options.publish ? publishAction(row.id, true) : null; }).then(saved);
          } });
        });
      });
      list.querySelectorAll("[data-del]").forEach(function (btn) {
        btn.addEventListener("click", async function () {
          var row = rowOf(btn, "data-del");
          if (!(await confirmDialog(t("Delete “{name}”?", { name: row.key })))) return;
          deleteObject(row.id).then(function () { load(); }).catch(function (e) { notice(t("Deleting failed: {error}", { error: e.message }), "error"); });
        });
      });
    }
    function load(keep) {
      if (!keep) clearNotice();
      gridAll(options.cls).then(function (items) {
        rows = items.sort(function (a, b) { return b.id - a.id; });
        render();
      }).catch(function (e) {
        list.innerHTML = "";
        notice(t("Could not load the list: {error}", { error: e.message }), "error");
      });
    }
    if (el("#create")) el("#create").addEventListener("click", function () {
      Promise.resolve(options.draft ? options.draft() : {}).then(function (draft) {
        openSettingsDialog({ title: options.title, meta: "", fields: options.fields(draft, true), save: function (values) {
          if (options.clean) options.clean(values);
          return createEntry(options.cls, options.key(values), values).then(function (answer) {
            var object = answer.object || answer;
            return options.publish ? publishAction(object.id, true) : null;
          }).then(saved);
        } });
      }).catch(failed);
    });
    el("#reload").addEventListener("click", function () { load(); });
    bindSettingsDialog();
    dlgEditing = dlgEditing || {};
    dlgEditing.load = function () { load(true); };
    load();
  }

  function initCompany() {
    initSimple({
      cls: "shop_company", title: t("Company"), publish: true, empty: t("No company yet. Invoices as PDF need one."),
      key: function (values) { return slugKey(values.name); },
      clean: function (values) { delete values.address; }, // only the parts are stored
      columns: (function () {
        var c = {};
        c[t("Company")] = function (d, r) { return "<strong>" + esc(d.name) + "</strong>" + (r.published ? "" : " " + badge(t("Draft"), "draft")); };
        c[t("Address")] = function (d) { return esc(formatAddressParts(addressPartsFromData(d, "address"))); };
        c[t("IBAN")] = function (d) { return esc(d.iban); };
        c[t("VAT number")] = function (d) { return esc(d.vat_number); };
        return c;
      })(),
      fields: function (d) {
        return [
          { name: "name", label: t("Company"), value: d.name },
          { name: "address", label: t("Address"), type: "address", prefix: "address", value: d },
          { name: "vat_number", label: t("VAT number"), value: d.vat_number },
          { name: "email", label: t("Email"), type: "email", value: d.email },
          { name: "phone", label: t("Phone"), value: d.phone },
          { name: "iban", label: t("IBAN"), value: d.iban, hint: t("Account for the QR bill. Normal and QR-IBAN work.") },
          { name: "terms", label: t("Payment terms"), type: "textarea", value: d.terms, hint: t("e.g. Payable within 30 days.") },
          { name: "active", label: t("Active"), type: "checkbox", value: d.active !== false }
        ];
      }
    });
  }

  function initLocations() {
    initSimple({
      cls: "shop_location", title: t("Location"), publish: true, empty: t("No location yet. The shop has one stock until you add one."),
      key: function (values) { return slugKey(values.title); },
      clean: function (values) {
        if (!values.title.trim()) throw new Error(t("Please check the input."));
        delete values.address; // only the parts are stored
      },
      // The first location takes over the stock that is already there.
      draft: function () { return gridAll("shop_location").then(function (rows) { return { main: !rows.length, pickup: true }; }); },
      columns: (function () {
        var c = {};
        c[t("Location")] = function (d, r) { return "<strong>" + esc(displayTitle(d, r.key)) + "</strong>" + (d.main ? " " + badge(t("Main location"), "pub") : "") + (r.published && d.active !== false ? "" : " " + badge(t("inactive"), "draft")); };
        c[t("Address")] = function (d) { return esc(formatAddressParts(addressPartsFromData(d, "address"))); };
        c[t("Delivery area")] = function (d) { return esc(listText(d.countries) || t("All countries")); };
        c[t("Pickup")] = function (d) { return esc(d.pickup ? t("Yes") : t("No")); };
        c[t("Company")] = function (d) { return esc(d.company || t("Company of the shop")); };
        return c;
      })(),
      fields: function (d) {
        return [
          { name: "title", label: t("Title"), value: typeof d.title === "object" ? displayTitle(d, "") : d.title },
          { name: "address", label: t("Address"), type: "address", prefix: "address", value: d },
          Object.assign(countryField(d), { label: t("Delivery area (comma-separated, empty = all countries)"), hint: t("A location that names the country comes before one for all countries.") }),
          { name: "main", label: t("Main location"), type: "checkbox", value: d.main === true, hint: t("Sells the stock entered in the products. Choose one location and keep it; the others have their own numbers.") },
          { name: "pickup", label: t("Pickup"), type: "checkbox", value: d.pickup === true, hint: t("Customers can collect here. This needs an active shipping method for pickup.") },
          { name: "info", label: t("Opening hours"), type: "textarea", rows: 2, value: d.info },
          { name: "order_email", label: t("Email for orders"), type: "email", value: d.order_email, hint: t("Gets a copy of each order mail of this location.") },
          { name: "company", label: t("Company (only if it differs)"), value: d.company, hint: t("With a name here, invoices of this location show these details instead of those of the shop.") },
          { name: "vat_number", label: t("VAT number"), value: d.vat_number },
          { name: "iban", label: t("IBAN"), value: d.iban },
          { name: "email", label: t("Email"), type: "email", value: d.email },
          { name: "phone", label: t("Phone"), value: d.phone },
          { name: "terms", label: t("Payment terms"), type: "textarea", rows: 2, value: d.terms },
          { name: "sort", label: t("Sort order"), type: "number", value: d.sort == null ? 0 : d.sort, hint: t("Among equal locations, the lowest number comes first.") },
          { name: "active", label: t("Active"), type: "checkbox", value: d.active !== false }
        ];
      }
    });
  }

  function amountField(name, label, value) {
    return { name: name, label: label, value: value == null ? "" : (Number(value) / 100).toFixed(2), parse: function (text) {
      var amount = Number(String(text).replace(",", ".").replace(/['\u2019\s]/g, ""));
      if (!(amount >= 0)) throw new Error(t("Please check the input."));
      return Math.round(amount * 100);
    } };
  }
  function initVouchers() {
    initSimple({
      cls: "shop_voucher", title: t("Gift voucher"), empty: t("No gift vouchers yet."),
      draft: function () { return shopApi("voucher-code").then(function (answer) { return { code: answer.code, currency: shopCurrency }; }); },
      key: function () { return "gutschein-" + Date.now().toString(36); },
      columns: (function () {
        var c = {};
        c[t("Code")] = function (d) { return "<code>" + esc(d.code) + "</code>"; };
        c[t("Balance")] = function (d) { return esc(money(d.balance, d.currency)); };
        c[t("Value")] = function (d) { return esc(money(d.amount, d.currency)); };
        c[t("Valid until")] = function (d) { return esc(String(d.valid_to || "").slice(0, 10)); };
        c[t("Status")] = function (d) { return d.active ? badge(t("Active"), "pub") : badge(t("Inactive"), "draft"); };
        return c;
      })(),
      fields: function (d, create) {
        return (create ? [{ name: "code", label: t("Code"), value: d.code }] : []).concat([
          amountField("amount", t("Value"), d.amount), amountField("balance", t("Balance"), d.balance),
          { name: "currency", label: t("Currency"), value: d.currency },
          { name: "valid_to", label: t("Valid until"), type: "date", value: String(d.valid_to || "").slice(0, 10) },
          { name: "note", label: t("Note (internal)"), type: "textarea", rows: 2, value: d.note },
          { name: "active", label: t("Active"), type: "checkbox", value: d.active !== false }
        ]);
      }
    });
  }

  function initReturns() {
    var NAMES = { requested: t("Requested"), approved: t("Approved"), declined: t("Declined"), received: t("Goods received"), refunded: t("Refunded") };
    initSimple({
      cls: "shop_return", title: t("Return"), empty: t("No returns yet."),
      columns: (function () {
        var c = {};
        c[t("Order")] = function (d) { return "<strong>" + esc(d.number || d.order) + "</strong><br>" + esc(String(d.date || "").slice(0, 10)); };
        c[t("Customer")] = function (d) { return esc(d.name) + "<br>" + esc(d.email); };
        c[t("Items")] = function (d) { return esc(d.items).replace(/\n/g, "<br>"); };
        c[t("Reason")] = function (d) { return esc(d.reason); };
        c[t("Status")] = function (d) { return badge(NAMES[d.status] || d.status, d.status === "requested" ? "draft" : "pub"); };
        return c;
      })(),
      fields: function (d) {
        return [
          { name: "status", label: t("Status"), type: "select", options: Object.keys(NAMES).map(function (key) { return [key, NAMES[key]]; }), value: d.status },
          { name: "message", label: t("Message to the customer"), type: "textarea", value: d.message, hint: t("Goes into the email about the new status, e.g. the address for the parcel.") }
        ];
      }
    });
  }

  function initReviews() {
    initSimple({
      cls: "shop_review", title: t("Review"), empty: t("No reviews yet."),
      columns: (function () {
        var c = {};
        c[t("Product")] = function (d) { return "<strong>" + esc(d.product) + "</strong>"; };
        c[t("Rating")] = function (d) { return esc(d.rating) + " / 5"; };
        c[t("Review")] = function (d) { return (d.title ? "<strong>" + esc(d.title) + "</strong><br>" : "") + esc(d.text); };
        c[t("Customer")] = function (d) { return esc(d.name) + "<br>" + esc(d.email); };
        c[t("Status")] = function (d, r) { return r.published ? badge(t("Published"), "pub") : badge(t("Waiting"), "draft"); };
        return c;
      })(),
      actions: function (r) { return [[r.published ? t("Unpublish") : t("Publish"), function () { return publishAction(r.id, !r.published); }]]; }
    });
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
      else if (location.pathname.indexOf("/taxes") >= 0) initTaxes();
      else if (location.pathname.indexOf("/company") >= 0) initCompany();
      else if (location.pathname.indexOf("/locations") >= 0) initLocations();
      else if (location.pathname.indexOf("/vouchers") >= 0) initVouchers();
      else if (location.pathname.indexOf("/returns") >= 0) initReturns();
      else if (location.pathname.indexOf("/reviews") >= 0) initReviews();
    }
    if (el("[data-redemptions]")) initRedemptions();
    if (el("#overview")) initOverview();
    if (el("#setup")) initSetup();
    if (el("#features")) initFeatures();
  }).catch(function (e) {
    notice(t("Could not load the session: {error}", { error: e.message }), "error");
  });
})();
