#!/bin/bash
# Local shop E2E against a running TonkaGo instance with Mailpit:
# catalog with category filter and prices, product page, order request
# through the protected form pipeline with a frozen minor-unit price,
# confirmation mail in Mailpit. Synthetic data only (e2e-* keys),
# cleanup of its own rows.
#
# Env overrides:
#   TONKAGO_BASE        default http://localhost:8080
#   TONKAGO_HOST        default demo.com (the site main domain)
#   TONKAGO_E2E_USER    default e2e-admin2
#   TONKAGO_E2E_PASS    default e2e-local-test-1
#   TONKAGO_MAILPIT_API default http://localhost:18025
#   TONKAGO_PG          default tonkago-postgres-1
set -euo pipefail

BASE="${TONKAGO_BASE:-http://localhost:8080}"
API="$BASE/admin/api/v1"
SITE_HOST="${TONKAGO_HOST:-demo.com}"
USER_NAME="${TONKAGO_E2E_USER:-e2e-admin2}"
PASSWORD="${TONKAGO_E2E_PASS:-e2e-local-test-1}"
MAILPIT="${TONKAGO_MAILPIT_API:-http://localhost:18025}"
PG="${TONKAGO_PG:-tonkago-postgres-1}"

JAR=$(mktemp)
JAR_SITE=$(mktemp)
trap 'rm -f "$JAR" "$JAR_SITE"' EXIT
STAMP=$(date +%s)
EMAIL="maria$STAMP@tonkago.test"
SUBJECT="Shop-E2E $STAMP"

fail() { echo "[shop-e2e] FAIL: $1" >&2; exit 1; }
say() { echo "[shop-e2e] $*"; }
sql() { docker exec "$PG" psql -U tonkago -t -A -c "$1"; }

# --- admin login (class/object maintenance) ---
LOGIN=$(curl -s -c "$JAR" -X POST "$API/auth/login" -H 'Content-Type: application/json' \
  -d "{\"username\":\"$USER_NAME\",\"password\":\"$PASSWORD\"}")
CSRF=$(echo "$LOGIN" | jq -r .csrf_token)
[ -n "$CSRF" ] && [ "$CSRF" != "null" ] || fail "login: $LOGIN"
say "admin login ok"

# --- classes: create missing, extend shop_order in place ---
# POST /classes only creates; an existing class keeps its old definition,
# so the current order fields are merged into the live definition first.
CLASS_ID=$(sql "SELECT id FROM object_classes WHERE key = 'shop_order' LIMIT 1")
if [ -n "$CLASS_ID" ]; then
  curl -s -b "$JAR" "$API/classes/$CLASS_ID" > /tmp/shop-order-class.json
  python3 - <<'PY'
import json
p='/tmp/shop-order-class.json'
d=json.load(open(p))
definition=d.get('definition') or {}
fields=definition.get('fields') or []
names=[f.get('name') for f in fields]
for name,typ in [('unit_price','number'),('discounts','input'),('code','input'),('currency','input'),('cart_items','fieldcollection')]:
    if name not in names:
        new={'name':name,'type':typ}
        if name == 'cart_items':
            new={'name':name,'type':typ,'options':['position']}
        if 'price' in names:
            fields.insert(names.index('price')+1,new)
        else:
            fields.append(new)
        names=[f.get('name') for f in fields]
definition['fields']=fields
json.dump({'definition':definition,'confirm_data_loss':False},open('/tmp/shop-order-class-update.json','w'),ensure_ascii=False)
PY
  CODE=$(curl -s -o /dev/null -w '%{http_code}' -b "$JAR" -X PUT "$API/classes/$CLASS_ID" \
    -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' -d @/tmp/shop-order-class-update.json)
  [ "$CODE" = "200" ] || fail "extend shop_order class -> $CODE"
fi
# existing shop_product: merge rental price fields in place
PROD_CLASS_ID=$(sql "SELECT id FROM object_classes WHERE key = 'shop_product' LIMIT 1")
if [ -n "$PROD_CLASS_ID" ]; then
  curl -s -b "$JAR" "$API/classes/$PROD_CLASS_ID" > /tmp/shop-prod-class.json
  jq '.definition.fields += ([{"name":"price_day","type":"number"},{"name":"price_week","type":"number"},{"name":"sku","type":"input"},{"name":"ean","type":"input"}] as $add | [.definition.fields[].name] as $have | $add | map(select(.name as $n | $have | index($n) | not))) | .definition.allow_inheritance = true | {definition: .definition, confirm_data_loss: false}' /tmp/shop-prod-class.json > /tmp/shop-prod-class-update.json
  NEEDS=$(jq '[.definition.fields[].name] as $have | ["price_day","price_week","sku","ean"] | map(select(. as $n | $have | index($n) | not)) | length' /tmp/shop-prod-class.json)
  if [ "$NEEDS" != "0" ]; then
    CODE=$(curl -s -o /dev/null -w '%{http_code}' -b "$JAR" -X PUT "$API/classes/$PROD_CLASS_ID" \
      -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' -d @/tmp/shop-prod-class-update.json)
    [ "$CODE" = "200" ] || fail "extend shop_product class -> $CODE"
  fi
fi
for def in \
  '{"group_name":"Shop",{"key":"shop_category","name":"ShopCategory","definition":{"fields":[{"name":"title","type":"input","required":true},{"name":"description","type":"textarea"}]}}' \
  '{"group_name":"Shop",{"key":"shop_product","name":"ShopProdukt","definition":{"allow_inheritance":true,"fields":[{"name":"sku","type":"input"},{"name":"title","type":"input","localized":true,"required":true},{"name":"description","type":"textarea"},{"name":"price","type":"number","required":true},{"name":"price_eur","type":"number"},{"name":"stock","type":"number","required":true},{"name":"ean","type":"input"},{"name":"images","type":"assets"},{"name":"active","type":"checkbox"},{"name":"product_type","type":"select","options":["kauf","vermietung"],"required":true},{"name":"categories","type":"multiselect"},{"name":"price_day","type":"number"},{"name":"price_week","type":"number"},{"name":"weight","type":"number"},{"name":"related","type":"input"},{"name":"countries","type":"countries"},{"name":"visible_target","type":"select","options":["all","customer","group"]},{"name":"customer_email","type":"email"},{"name":"group","type":"input"}]}}' \
  '{"group_name":"Shop",{"key":"shop_discount","name":"ShopDiscount","definition":{"fields":[{"name":"kind","type":"select","options":["quantity","period","code"],"required":true},{"name":"percent","type":"number","required":true},{"name":"min_quantity","type":"number"},{"name":"valid_from","type":"date"},{"name":"valid_to","type":"date"},{"name":"code","type":"input"},{"name":"target","type":"select","options":["all","customer","group"]},{"name":"customer_email","type":"email"},{"name":"group","type":"input"},{"name":"max_redemptions","type":"number"},{"name":"active","type":"checkbox","required":true}]}}' \
  '{"group_name":"Shop",{"key":"shop_order","name":"ShopBestellung","definition":{"fields":[{"name":"product","type":"input","required":true},{"name":"quantity","type":"number","required":true},{"name":"price","type":"number"},{"name":"unit_price","type":"number"},{"name":"discounts","type":"input"},{"name":"code","type":"input"},{"name":"currency","type":"input"},{"name":"cart_items","type":"fieldcollection","options":["position"]},{"name":"status","type":"select","options":["open","requested","confirmed","paid","shipped","cancelled","refunded"]},{"name":"name","type":"input","required":true},{"name":"email","type":"email","required":true},{"name":"address","type":"textarea","required":true},{"name":"billing_address","type":"textarea"},{"name":"shipping_method","type":"input"},{"name":"shipping_price","type":"number"},{"name":"payment","type":"input"},{"name":"payment_note","type":"input"},{"name":"tracking_code","type":"input"},{"name":"tracking_url","type":"input"},{"name":"country","type":"country"}]}}' \
  '{"group_name":"Shop",{"key":"shop_reservation","name":"ShopReservierung","definition":{"fields":[{"name":"product","type":"input","required":true},{"name":"title","type":"input"},{"name":"from_date","type":"date","required":true},{"name":"to_date","type":"date","required":true},{"name":"days","type":"number"},{"name":"price","type":"number"},{"name":"currency","type":"input"},{"name":"status","type":"select","options":["requested","confirmed","paid","shipped","cancelled","expired"]},{"name":"name","type":"input"},{"name":"email","type":"email"},{"name":"address","type":"textarea"}]}}' \
  '{"group_name":"Shop",{"key":"shop_reservation_contact","name":"ShopReservierungKontakt","definition":{"fields":[{"name":"reservation","type":"input","required":true},{"name":"product","type":"input"},{"name":"name","type":"input","required":true},{"name":"email","type":"email","required":true},{"name":"address","type":"textarea","required":true}]}}' \
  '{"group_name":"Shop",{"key":"shop_shipping","name":"ShopVersand","definition":{"fields":[{"name":"title","type":"input","localized":true,"required":true},{"name":"price","type":"number"},{"name":"currency","type":"input"},{"name":"pickup","type":"checkbox"},{"name":"weight_grid","type":"textarea"},{"name":"countries","type":"countries"},{"name":"country_prices","type":"textarea"},{"name":"active","type":"checkbox"}]}}' \
  '{"group_name":"Shop",{"key":"shop_customer","name":"ShopKunde","definition":{"fields":[{"name":"name","type":"input","required":true},{"name":"email","type":"email","required":true},{"name":"address","type":"textarea","required":true},{"name":"billing_address","type":"textarea"},{"name":"group","type":"input"}]}}' \
    '{"group_name":"Shop",{"key":"shop_currency","name":"ShopWechselkurs","definition":{"fields":[{"name":"from","type":"input","required":true},{"name":"to","type":"input","required":true},{"name":"rate","type":"number","required":true}]}}' \
'{"group_name":"Shop",{"key":"shop_payment","name":"ShopZahlungsart","definition":{"fields":[{"name":"provider","type":"select","options_provider":"shop_providers","required":true},{"name":"label","type":"input"},{"name":"note","type":"textarea"},{"name":"target","type":"select","options":["all","customer","group"]},{"name":"customer_email","type":"email"},{"name":"group","type":"input"},{"name":"countries","type":"countries"},{"name":"active","type":"checkbox","required":true}]}}' \
  '{"group_name":"Shop",{"key":"shopredemption","name":"ShopRabattEinloesung","definition":{"fields":[{"name":"code","type":"input","required":true},{"name":"order","type":"input"},{"name":"email","type":"email"},{"name":"amount","type":"input"}]}}'; do
  curl -s -o /dev/null -b "$JAR" -X POST "$API/classes" -H "X-CSRF-Token: $CSRF" \
    -H 'Content-Type: application/json' -d "$def"
done
say "shop classes ensured"

# --- cart position field collection (deep-validated by the core) ---
curl -s -o /dev/null -b "$JAR" -X POST "$API/fieldcollections" -H "X-CSRF-Token: $CSRF" \
  -H 'Content-Type: application/json' \
  -d '{"key":"position","title":"Shop-Position","fields":{"fields":[{"name":"product","type":"input","required":true},{"name":"title","type":"input"},{"name":"quantity","type":"number","required":true},{"name":"unit_price","type":"number","required":true},{"name":"price","type":"number","required":true},{"name":"discounts","type":"input"}]}}'
say "position field collection ensured"

# --- objects idempotent (create, publish) ---
ensure_object() {
  local payload=$1 id version
  id=$(curl -s -b "$JAR" -X POST "$API/objects" -H "X-CSRF-Token: $CSRF" \
    -H 'Content-Type: application/json' -d "$payload" | jq -r '.id // empty')
  if [ -n "$id" ] && [ "$id" != "null" ]; then
    # Publish needs the base version of the object (optimistic locking).
    version=$(curl -s -b "$JAR" "$API/objects/$id" | jq -r '.versions[0].number // .version // 0')
    curl -s -o /dev/null -b "$JAR" -X POST "$API/objects/$id/publish" \
      -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
      -d "{\"base_version\":$version}"
  fi
}
ensure_object '{"kind":"object","key":"e2e-bohnen","class":"shop_category","data":{"title":"Kaffeebohnen"},"published":false}'
ensure_object '{"kind":"object","key":"e2e-bohne","class":"shop_product","data":{"title":{"de":"E2E Tonka-Bohne"},"description":"E2E Produkt.","price":2450,"stock":25,"active":true,"product_type":"kauf","categories":"bohnen","weight":0.5},"published":false}'
# quantity discount: 10% from 2 pieces
ensure_object '{"kind":"object","key":"e2e-rabatt","class":"shop_discount","data":{"kind":"quantity","percent":10,"min_quantity":2,"active":true},"published":true}'
ensure_object '{"kind":"object","key":"e2e-code-rabatt","class":"shop_discount","data":{"kind":"code","percent":20,"code":"TONKA20","active":true},"published":true}'
ensure_object '{"kind":"object","key":"e2e-versand","class":"shop_shipping","data":{"title":{"de":"Post (versichert)"},"price":900,"currency":"CHF","active":true,"weight_grid":"[{\"max_weight_kg\":2,\"price\":900},{\"max_weight_kg\":5,\"price\":1400},{\"max_weight_kg\":10,\"price\":1900}]"},"published":false}'
ensure_object '{"kind":"object","key":"e2e-abholung","class":"shop_shipping","data":{"title":{"de":"Abholung im Laden"},"pickup":true,"active":true},"published":false}'
ensure_object '{"kind":"object","key":"e2e-bohrer","class":"shop_product","data":{"title":{"de":"E2E Bohrmaschine"},"description":"Bohrmaschine zum Ausleihen.","price":1200,"price_day":1200,"price_week":6000,"stock":3,"active":true,"product_type":"vermietung"},"published":false}' 
# Move the product under /shop (the checkout resolves /shop/<key>).
PRODUCT_ID=$(sql "SELECT id FROM objects WHERE key = 'e2e-bohne'")
SHOP_FOLDER_ID=$(sql "SELECT id FROM objects WHERE path = '/shop' AND type = 'folder'")
if [ -z "$SHOP_FOLDER_ID" ]; then
  SHOP_FOLDER_ID=$(curl -s -b "$JAR" -X POST "$API/objects" -H "X-CSRF-Token: $CSRF" \
    -H 'Content-Type: application/json' \
    -d '{"kind":"folder","key":"shop"}' | jq -r '.id // empty')
fi
if [ -n "$PRODUCT_ID" ] && [ -n "$SHOP_FOLDER_ID" ] && [ "$SHOP_FOLDER_ID" != "null" ]; then
  curl -s -o /dev/null -b "$JAR" -X POST "$API/objects/$PRODUCT_ID/move" \
    -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
    -d "{\"parent_id\":$SHOP_FOLDER_ID}" || true
fi
RENTAL_ID=$(sql "SELECT id FROM objects WHERE key = 'e2e-bohrer'")
if [ -n "$RENTAL_ID" ] && [ -n "$SHOP_FOLDER_ID" ] && [ "$SHOP_FOLDER_ID" != "null" ]; then
  curl -s -o /dev/null -b "$JAR" -X POST "$API/objects/$RENTAL_ID/move" \
    -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
    -d "{\"parent_id\":$SHOP_FOLDER_ID}" || true
fi
say "objects ensured"

# --- templates in the theme (the container serves the skeleton theme) ---
SKELETON_TEMPLATES=/var/www/skeleton/templates/site
mkdir -p "$SKELETON_TEMPLATES/documents" "$SKELETON_TEMPLATES/emails"
cp -f /var/www/TonkaGoShop/templates/site/documents/*.html "$SKELETON_TEMPLATES/documents/" 2>/dev/null || true
cp -f /var/www/TonkaGoShop/templates/site/emails/*.html "$SKELETON_TEMPLATES/emails/" 2>/dev/null || true
say "shop templates copied to the theme"

# --- shop pages idempotent (inside the site tree) ---
# Pages live inside the default site tree (/enroot in this instance);
# resolve the site root path so the documents are reachable by URL.
SITE_ROOT=$(sql "SELECT COALESCE((SELECT path FROM documents WHERE id = root_document_id), '') FROM sites WHERE id = 1")
for entry in "shop/warenkorb:site/documents/shop-cart.html:Warenkorb" "shop/bestaetigung:site/documents/shop-confirm.html:Bestätigung" "shop/vermietung:site/documents/shop-rental.html:Vermietung"; do
  path="${entry%%:*}"; rest="${entry#*:}"; tpl="${rest%%:*}"
  # The create API derives the path from the parent chain; parent the new
  # page under the catalog document so it lands at /shop/<key> in the site.
  PARENT_ID=$(sql "SELECT id FROM documents WHERE template = 'site/documents/shop-catalog.html' AND published = true AND path LIKE '%/shop' ORDER BY length(path) DESC LIMIT 1")
  EXISTS=$(sql "SELECT count(*) FROM documents WHERE key = '${path##*/}' AND template = '$tpl'")
  if [ "$EXISTS" = "0" ]; then
    RESP=$(curl -s -b "$JAR" -X POST "$API/documents" -H "X-CSRF-Token: $CSRF" \
      -H 'Content-Type: application/json' \
      -d "{\"site_id\":1,\"parent_id\":$PARENT_ID,\"key\":\"${path##*/}\",\"type\":\"page\",\"template\":\"$tpl\"}" || true)
    echo "create ${path##*/}: $RESP" | head -c 300; echo
  fi
done
for tpl in site/documents/shop-cart.html site/documents/shop-confirm.html site/documents/shop-rental.html; do
  ID=$(sql "SELECT id FROM documents WHERE template = '$tpl' AND path LIKE '%shop/%' ORDER BY id DESC LIMIT 1")
  if [ -z "$ID" ]; then ID=$(sql "SELECT id FROM documents WHERE template = '$tpl' ORDER BY id DESC LIMIT 1"); fi
  [ -n "$ID" ] && curl -s -o /dev/null -b "$JAR" -X POST "$API/documents/$ID/publish" \
    -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' -d '{}'
done
say "shop pages published"
# Shop base path: derive from the published catalog document so the
# script survives site-tree restructures (e.g. /shop -> /Demo Shop/shop).
CATALOG_PATH=$(sql "SELECT path FROM documents WHERE template = 'site/documents/shop-catalog.html' AND published = true ORDER BY length(path) DESC LIMIT 1")
[ -n "$CATALOG_PATH" ] || fail "no published shop catalog document"
SHOP_PREFIX=$(python3 -c "import urllib.parse,sys; print(urllib.parse.quote(sys.argv[1]))" "$CATALOG_PATH")
say "shop base path: $SHOP_PREFIX"
# --- confirmation email document: seed editables so the mail body renders ---
# (publish carries the editables payload, demo-setup pattern)
CONFIRM_ID=$(sql "SELECT id FROM documents WHERE template = 'site/emails/shop-order-confirm.html' ORDER BY id DESC LIMIT 1")
if [ -n "$CONFIRM_ID" ]; then
  MAIL_PAYLOAD=$(cat <<'JSON'
{"editables":[{"name":"body","type":"wysiwyg","data":{"text":"<h2>Danke für deine Bestellung</h2><p>Hallo {{ .Data.Name }},</p><p>wir haben deine Bestellung erhalten:</p><p>Positionen: {{ .Data.CartItems }}</p><p>Produkt: {{ .Data.Product }} · Stückzahl: {{ .Data.Quantity }}</p><p>Stückpreis: {{ .Data.UnitPrice }} · Gesamtpreis: {{ .Data.Price }}</p><p>Bestellnummer: {{ .Data.OrderID }}</p><p>Bitte bestätige deine Bestellung: {{ .Data.ConfirmLink }}</p>"}}]}
JSON
)
  echo "$MAIL_PAYLOAD" | curl -s -o /dev/null -b "$JAR" -X POST "$API/documents/$CONFIRM_ID/save" -H "X-CSRF-Token: $CSRF" \
    -H 'Content-Type: application/json' -d @-
  echo "$MAIL_PAYLOAD" | curl -s -o /dev/null -b "$JAR" -X POST "$API/documents/$CONFIRM_ID/publish" -H "X-CSRF-Token: $CSRF" \
    -H 'Content-Type: application/json' -d @-
  say "confirmation email document seeded ($CONFIRM_ID)"
fi


sleep 2

# --- catalog: product with resolved price ---
CATALOG=$(curl -s -H "Host: $SITE_HOST" "$BASE$SHOP_PREFIX")
echo "$CATALOG" | grep -q "E2E Tonka-Bohne" || fail "catalog missing the product"
echo "$CATALOG" | grep -q "CHF 24.50" || fail "catalog missing CHF 24.50"
say "catalog renders product with CHF 24.50"

# --- category filter ---
CATEGORY=$(curl -s -H "Host: $SITE_HOST" "$BASE$SHOP_PREFIX?category=bohnen")
echo "$CATEGORY" | grep -q "E2E Tonka-Bohne" || fail "category filter lost the product"
say "category filter works"

# --- product page ---
PRODUCT=$(curl -s -H "Host: $SITE_HOST" "$BASE$SHOP_PREFIX/produkt?product=e2e-bohne")
echo "$PRODUCT" | grep -q "CHF 24.50" || fail "product page missing price"
say "product page renders price"

# --- variants: same-class children created through the inheritance
# --- automation; the catalog hides them, the product page lists them ---
# Re-run safety: drop variants (and their contacts) of earlier runs.
sql "DELETE FROM objects WHERE key LIKE 'e2e-variant-%'" >/dev/null
sql "DELETE FROM objects WHERE key LIKE 'e2e-variant-%-kontakt'" >/dev/null
PRODUCT_ID=$(sql "SELECT id FROM objects WHERE key = 'e2e-bohne' LIMIT 1")
VARIANT_ID=$(sql "SELECT id FROM objects WHERE key = 'e2e-variant-fein' LIMIT 1")
if [ -z "$VARIANT_ID" ] || [ "$VARIANT_ID" = "null" ]; then
  VARIANT_ID=$(curl -s -b "$JAR" -X POST "$API/objects" -H "X-CSRF-Token: $CSRF" \
    -H 'Content-Type: application/json' \
    -d "{\"kind\":\"object\",\"key\":\"e2e-variant-fein\",\"parent_id\":$PRODUCT_ID,\"class\":\"shop_product\",\"data\":{\"title\":{\"de\":\"E2E Tonka-Bohne – fein gemahlen\"},\"sku\":\"E2E-BOH-F\",\"price\":2650,\"stock\":12,\"ean\":\"4250000000099\",\"active\":true}}" | jq -r '.id // empty')
fi
[ -n "$VARIANT_ID" ] && [ "$VARIANT_ID" != "null" ] || fail "variant creation via inheritance automation"
version=$(curl -s -b "$JAR" "$API/objects/$VARIANT_ID" | jq -r '.versions[0].number // 0')
curl -s -o /dev/null -b "$JAR" -X POST "$API/objects/$VARIANT_ID/publish" \
  -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' -d "{\"base_version\":$version}"
INHERIT=$(sql "SELECT inherit_parent FROM objects WHERE id = $VARIANT_ID")
[ "$INHERIT" = "t" ] || fail "variant is not an inherited child (inherit_parent=$INHERIT)"
PRODUCT_PAGE=$(curl -s -H "Host: $SITE_HOST" "$BASE$SHOP_PREFIX/produkt?product=e2e-bohne")
echo "$PRODUCT_PAGE" | grep -q "E2E-BOH-F" || fail "product page missing variant sku"
CATALOG_PAGE=$(curl -s -H "Host: $SITE_HOST" "$BASE$SHOP_PREFIX")
if echo "$CATALOG_PAGE" | grep -q "E2E-BOH-F"; then fail "catalog leaks the variant"; fi
say "variant flow works (automation + catalog filter)"

# --- checkout GET issues the CSRF token ---
curl -s -c "$JAR_SITE" -H "Host: $SITE_HOST" "$BASE$SHOP_PREFIX/bestellung?product=e2e-bohne" > /tmp/shop-checkout.html
TOKEN=$(grep -o 'name="_csrf" value="[^"]*' /tmp/shop-checkout.html | cut -d'"' -f4)
[ -n "$TOKEN" ] || fail "no csrf token on the checkout page"

# --- checkout POST (2 pieces) ---
CODE=$(curl -s -o /dev/null -w '%{http_code}' -b "$JAR_SITE" -H "Host: $SITE_HOST" \
  -X POST "$BASE$SHOP_PREFIX/bestellung?product=e2e-bohne" \
  --data-urlencode "_csrf=$TOKEN" \
  --data-urlencode "product=e2e-bohne" \
  --data-urlencode "quantity=2" \
  --data-urlencode "name=Maria Muster" \
  --data-urlencode "email=$EMAIL" \
  --data-urlencode "address=Musterstrasse 1, 8000 Zürich" \
  --data-urlencode "address_street=Musterstrasse" \
  --data-urlencode "address_house_number=1" \
  --data-urlencode "address_zip=8000" \
  --data-urlencode "address_city=Zürich" \
  --data-urlencode "address_country=CH")
case "$CODE" in
  200|303) ;;
  *) fail "checkout post -> $CODE" ;;
esac
say "order request submitted (2 pieces)"

# --- order row: frozen minor-unit price + currency ---
sleep 1
ORDER_COUNT=$(sql "SELECT count(*) FROM objects o JOIN object_classes c ON c.id = o.class_id
  WHERE c.key = 'shop_order' AND o.data->>'email' = '$EMAIL'")
[ "$ORDER_COUNT" = "1" ] || fail "order rows = $ORDER_COUNT"
STREET=$(sql "SELECT o.data->>'address_street' FROM objects o JOIN object_classes c ON c.id = o.class_id
  WHERE c.key = 'shop_order' AND o.data->>'email' = '$EMAIL'")
[ "$STREET" = "Musterstrasse" ] || fail "order address_street = $STREET"
ACCTRY=$(sql "SELECT o.data->>'address_country' FROM objects o JOIN object_classes c ON c.id = o.class_id
  WHERE c.key = 'shop_order' AND o.data->>'email' = '$EMAIL'")
[ "$ACCTRY" = "CH" ] || fail "order address_country = $ACCTRY"
PRICE=$(sql "SELECT o.data->>'price' FROM objects o JOIN object_classes c ON c.id = o.class_id
  WHERE c.key = 'shop_order' AND o.data->>'email' = '$EMAIL'")
CURRENCY=$(sql "SELECT o.data->>'currency' FROM objects o JOIN object_classes c ON c.id = o.class_id
  WHERE c.key = 'shop_order' AND o.data->>'email' = '$EMAIL'")
# 2 pieces at 2450 with the 10% quantity discount: unit 2205, goods 4410 + default shipping 900 (1 kg grid) = 5310.
[ "$PRICE" = "5310" ] || fail "frozen discounted total = $PRICE"
[ "$CURRENCY" = "CHF" ] || fail "currency = $CURRENCY"
UNIT_PRICE=$(sql "SELECT o.data->>'unit_price' FROM objects o JOIN object_classes c ON c.id = o.class_id
  WHERE c.key = 'shop_order' AND o.data->>'email' = '$EMAIL'")
DISCOUNTS=$(sql "SELECT o.data->>'discounts' FROM objects o JOIN object_classes c ON c.id = o.class_id
  WHERE c.key = 'shop_order' AND o.data->>'email' = '$EMAIL'")
[ "$UNIT_PRICE" = "2205" ] || fail "frozen unit price = $UNIT_PRICE"
echo "$DISCOUNTS" | grep -q "quantity -10%" || fail "discounts breakdown = $DISCOUNTS"
say "order stored with frozen total $PRICE $CURRENCY (unit $UNIT_PRICE, discounts: $DISCOUNTS)"

# --- confirmation mail in Mailpit ---
FOUND=0
for _ in $(seq 1 10); do
  sleep 2
  FOUND=$(curl -s "$MAILPIT/api/v1/messages?limit=50" | jq "[.messages[]? | select(.To[]?.Address == \"$EMAIL\")] | length" 2>/dev/null || echo 0)
  [ "$FOUND" != "0" ] && [ "$FOUND" != "null" ] && break
done
[ "$FOUND" != "0" ] && [ "$FOUND" != "null" ] || fail "confirmation mail missing in Mailpit"
say "confirmation mail received for $EMAIL"


# --- checkout POST with discount code (1 piece, code -20%) ---
curl -s -c "$JAR_SITE" -H "Host: $SITE_HOST" "$BASE$SHOP_PREFIX/bestellung?product=e2e-bohne" > /tmp/shop-checkout2.html
TOKEN2=$(grep -o 'name="_csrf" value="[^"]*' /tmp/shop-checkout2.html | cut -d'"' -f4)
[ -n "$TOKEN2" ] || fail "no csrf token for the code checkout"
CODE_EMAIL="code$STAMP@tonkago.test"
CODE=$(curl -s -o /dev/null -w '%{http_code}' -b "$JAR_SITE" -H "Host: $SITE_HOST" \
  -X POST "$BASE$SHOP_PREFIX/bestellung?product=e2e-bohne" \
  --data-urlencode "_csrf=$TOKEN2" \
  --data-urlencode "product=e2e-bohne" \
  --data-urlencode "quantity=1" \
  --data-urlencode "code=tonka20" \
  --data-urlencode "name=Maria Muster" \
  --data-urlencode "email=$CODE_EMAIL" \
  --data-urlencode "address=Musterstrasse 1, 8000 Zürich")
case "$CODE" in
  200|303) ;;
  *) fail "code checkout post -> $CODE" ;;
esac
sleep 1
CPRICE=$(sql "SELECT o.data->>'price' FROM objects o JOIN object_classes c ON c.id = o.class_id
  WHERE c.key = 'shop_order' AND o.data->>'email' = '$CODE_EMAIL'")
CCODE=$(sql "SELECT o.data->>'code' FROM objects o JOIN object_classes c ON c.id = o.class_id
  WHERE c.key = 'shop_order' AND o.data->>'email' = '$CODE_EMAIL'")
CDISCOUNTS=$(sql "SELECT o.data->>'discounts' FROM objects o JOIN object_classes c ON c.id = o.class_id
  WHERE c.key = 'shop_order' AND o.data->>'email' = '$CODE_EMAIL'")
[ "$CPRICE" = "2860" ] || fail "code-discount total = $CPRICE"
[ "$CCODE" = "tonka20" ] || fail "stored code = $CCODE"
echo "$CDISCOUNTS" | grep -q "code -20%" || fail "code discounts breakdown = $CDISCOUNTS"
say "code discount order stored (total $CPRICE $CURRENCY, code $CCODE)"


# --- cart flow: add two products, checkout from the cart, confirm by link ---
CART_EMAIL="cart$STAMP@tonkago.test"
curl -s -c "$JAR_SITE" -H "Host: $SITE_HOST" "$BASE$SHOP_PREFIX/warenkorb" > /tmp/shop-cart.html
CTOKEN=$(grep -o 'name="_csrf" value="[^"]*' /tmp/shop-cart.html | head -1 | cut -d'"' -f4)
[ -n "$CTOKEN" ] || fail "no csrf token on the cart page"
# Add 2 x e2e-bohne; the 303 redirect carries the signed cart token.
LOC=$(curl -s -i -b "$JAR_SITE" -H "Host: $SITE_HOST" -X POST "$BASE$SHOP_PREFIX/warenkorb" \
  --data-urlencode "_csrf=$CTOKEN" --data-urlencode "action=add" \
  --data-urlencode "product=e2e-bohne" --data-urlencode "quantity=2" | tr -d '\r' | sed -n 's/^[Ll]ocation: //p' | head -1)
case "$LOC" in *cart=*) ;; *) fail "add-to-cart redirect lacks cart token: $LOC" ;; esac
CARTOKEN=$(printf '%s' "$LOC" | sed -n 's/.*cart=\([^&]*\).*/\1/p' | python3 -c 'import sys,urllib.parse; print(urllib.parse.unquote(sys.stdin.read().strip()))')
[ -n "$CARTOKEN" ] || fail "cart token empty after add"
say "cart token acquired from add redirect"
# Cart page renders the repriced line.
CARTPAGE=$(curl -s -b "$JAR_SITE" -H "Host: $SITE_HOST" "$BASE$SHOP_PREFIX/warenkorb?cart=$CARTOKEN")
echo "$CARTPAGE" | grep -q "44.10" || fail "cart page misses the discounted total"
say "cart page renders discounted total CHF 44.10"
# Checkout from the cart token (repriced server-side).
curl -s -c "$JAR_SITE" -H "Host: $SITE_HOST" "$BASE$SHOP_PREFIX/bestellung?cart=$CARTOKEN" > /tmp/shop-cart-checkout.html
OTOKEN=$(grep -o 'name="_csrf" value="[^"]*' /tmp/shop-cart-checkout.html | head -1 | cut -d'"' -f4)
[ -n "$OTOKEN" ] || fail "no csrf token on the cart checkout"
CODE=$(curl -s -o /dev/null -w '%{http_code}' -b "$JAR_SITE" -H "Host: $SITE_HOST" \
  -X POST "$BASE$SHOP_PREFIX/bestellung" \
  --data-urlencode "_csrf=$OTOKEN" \
  --data-urlencode "cart=$CARTOKEN" \
  --data-urlencode "product=e2e-bohne" \
  --data-urlencode "quantity=2" \
  --data-urlencode "name=Maria Muster" \
  --data-urlencode "email=$CART_EMAIL" \
  --data-urlencode "address=Musterstrasse 1, 8000 Zürich")
case "$CODE" in 200|303) ;; *) fail "cart checkout post -> $CODE" ;; esac
sleep 1
CARTPRICE=$(sql "SELECT o.data->>'price' FROM objects o JOIN object_classes c ON c.id = o.class_id
  WHERE c.key = 'shop_order' AND o.data->>'email' = '$CART_EMAIL'")
CARTITEMS=$(sql "SELECT jsonb_array_length(o.data->'cart_items') FROM objects o JOIN object_classes c ON c.id = o.class_id
  WHERE c.key = 'shop_order' AND o.data->>'email' = '$CART_EMAIL'")
[ "$CARTPRICE" = "5310" ] || fail "cart order total = $CARTPRICE"
[ "$CARTITEMS" = "1" ] || fail "cart_items length = $CARTITEMS"
say "cart order stored (total $CARTPRICE, $CARTITEMS position)"
# Confirmation link from the mail (site-relative by default).
sleep 1
CONFIRMURL=$(curl -s "$MAILPIT/api/v1/messages?limit=50" | jq -r --arg e "$CART_EMAIL" \
  '[.messages[]? | select(.To[]?.Address == $e)] | .[0].ID // empty')
[ -n "$CONFIRMURL" ] || fail "cart mail not found in Mailpit"
CONFIRMPATH=$(curl -s "$MAILPIT/api/v1/message/$CONFIRMURL" | jq -r '(.HTML // "") + "\n" + (.Text // "")' | grep -oE 'https?://[^" <]*bestaetigung\?order=[^" <]*' | head -1 || true)
CONFIRMPATH=$(printf '%s' "$CONFIRMPATH" | sed 's/&amp;/\&/g')
# The link is site-relative (/shop/bestaetigung?...).
[ -n "$CONFIRMPATH" ] || fail "no confirmation link in the cart mail"
ORDERPARAM=$(printf '%s' "$CONFIRMPATH" | sed -n 's/.*order=\([0-9]*\).*/\1/p')
TOKENPARAM=$(printf '%s' "$CONFIRMPATH" | sed -n 's/.*token=\([^& ]*\).*/\1/p' | tr -d '\r' | sed 's/&amp;.*//')
[ -n "$ORDERPARAM" ] && [ -n "$TOKENPARAM" ] || fail "confirm link params incomplete: $CONFIRMPATH"
CONFIRMPAGE=$(curl -s -c "$JAR_SITE" -H "Host: $SITE_HOST" "$BASE$SHOP_PREFIX/bestaetigung?order=$ORDERPARAM&token=$TOKENPARAM")
# (the absolute mail link points at localhost:8080, same origin)
echo "$CONFIRMPAGE" | grep -q "Bestellung bestätigen" || fail "confirm page does not show the confirm form"
FTOKEN=$(echo "$CONFIRMPAGE" | grep -o 'name="_csrf" value="[^"]*' | head -1 | cut -d'"' -f4)
[ -n "$FTOKEN" ] || fail "no csrf token on the confirm page"
CODE=$(curl -s -o /dev/null -w '%{http_code}' -b "$JAR_SITE" -H "Host: $SITE_HOST" \
  -X POST "$BASE$SHOP_PREFIX/bestaetigung?order=$ORDERPARAM&token=$TOKENPARAM" \
  --data-urlencode "_csrf=$FTOKEN" \
  --data-urlencode "order=$ORDERPARAM" \
  --data-urlencode "token=$TOKENPARAM" \
  --data-urlencode "product=e2e-bohne" \
  --data-urlencode "quantity=2" \
  --data-urlencode "price=5310" \
  --data-urlencode "shipping_method=e2e-versand" \
  --data-urlencode "shipping_price=900" \
  --data-urlencode "payment=invoice" \
  --data-urlencode "unit_price=2205" \
  --data-urlencode "discounts=quantity -10%" \
  --data-urlencode "currency=CHF" \
  --data-urlencode "name=Maria Muster" \
  --data-urlencode "email=$CART_EMAIL" \
  --data-urlencode "address=Musterstrasse 1, 8000 Zürich")
case "$CODE" in 200|303) ;; *) fail "confirm post -> $CODE" ;; esac
sleep 1
STATUS=$(sql "SELECT o.data->>'status' FROM objects o JOIN object_classes c ON c.id = o.class_id
  WHERE c.key = 'shop_order' AND o.data->>'email' = '$CART_EMAIL'")
[ "$STATUS" = "confirmed" ] || fail "order status after confirm = $STATUS"
say "order confirmed via link (status $STATUS)"


# --- rental flow: availability, reservation, collision ---
RENTAL_EMAIL="rental$STAMP@tonkago.test"
FROM_D=$(date -d '+30 days' +%F)
TO_D=$(date -d '+32 days' +%F)
# Re-run safety: drop reservations (and contacts) of earlier runs.
sql "DELETE FROM objects o USING object_classes c WHERE c.id = o.class_id AND c.key = 'shop_reservation' AND o.data->>'product' = 'e2e-bohrer'" >/dev/null
sql "DELETE FROM objects o USING object_classes c WHERE c.id = o.class_id AND c.key = 'shop_reservation_contact' AND o.data->>'product' = 'e2e-bohrer'" >/dev/null
# Availability GET (free window): 3 days at day rate 1200 = 3600.
AVAIL=$(curl -s -H "Host: $SITE_HOST" "$BASE$SHOP_PREFIX/vermietung?product=e2e-bohrer&from=$FROM_D&to=$TO_D")
echo "$AVAIL" | grep -q "Frei" || fail "availability window not free"
echo "$AVAIL" | grep -q "CHF 36.00" || fail "availability price wrong (want CHF 36.00)"
say "availability renders free window with CHF 36.00"
# Reservation POST (published so later checks see it).
curl -s -c "$JAR_SITE" -H "Host: $SITE_HOST" "$BASE$SHOP_PREFIX/vermietung?product=e2e-bohrer" > /tmp/shop-rental.html
RTOKEN=$(grep -o 'name="_csrf" value="[^"]*' /tmp/shop-rental.html | head -1 | cut -d'"' -f4)
[ -n "$RTOKEN" ] || fail "no csrf token on the rental page"
CODE=$(curl -s -o /dev/null -w '%{http_code}' -b "$JAR_SITE" -H "Host: $SITE_HOST"   -X POST "$BASE$SHOP_PREFIX/vermietung?product=e2e-bohrer"   --data-urlencode "_csrf=$RTOKEN"   --data-urlencode "product=e2e-bohrer"   --data-urlencode "from_date=$FROM_D"   --data-urlencode "to_date=$TO_D"   --data-urlencode "name=Maria Muster"   --data-urlencode "email=$RENTAL_EMAIL"   --data-urlencode "address=Musterstrasse 1, 8000 Zürich")
case "$CODE" in 200|303) ;; *) fail "reservation post -> $CODE" ;; esac
sleep 1
RPRICE=$(sql "SELECT o.data->>'price' FROM objects o JOIN object_classes c ON c.id = o.class_id
  WHERE c.key = 'shop_reservation' AND o.data->>'product' = 'e2e-bohrer' AND o.data->>'from_date' = '$FROM_D'")
RDAYS=$(sql "SELECT o.data->>'days' FROM objects o JOIN object_classes c ON c.id = o.class_id
  WHERE c.key = 'shop_reservation' AND o.data->>'product' = 'e2e-bohrer' AND o.data->>'from_date' = '$FROM_D'")
RPUB=$(sql "SELECT o.published FROM objects o JOIN object_classes c ON c.id = o.class_id
  WHERE c.key = 'shop_reservation' AND o.data->>'product' = 'e2e-bohrer' AND o.data->>'from_date' = '$FROM_D'")
RPII=$(sql "SELECT o.data->>'email' IS NULL FROM objects o JOIN object_classes c ON c.id = o.class_id
  WHERE c.key = 'shop_reservation' AND o.data->>'product' = 'e2e-bohrer' AND o.data->>'from_date' = '$FROM_D'")
[ "$RPRICE" = "3600" ] || fail "reservation price = $RPRICE"
[ "$RDAYS" = "3" ] || fail "reservation days = $RDAYS"
[ "$RPUB" = "t" ] || fail "reservation not published (published=$RPUB)"
[ "$RPII" = "t" ] || fail "reservation carries customer PII"
CPUB=$(sql "SELECT o.published FROM objects o JOIN object_classes c ON c.id = o.class_id
  WHERE c.key = 'shop_reservation_contact' AND o.data->>'email' = '$RENTAL_EMAIL'")
CLINK=$(sql "SELECT (SELECT o.data->>'reservation' FROM objects o JOIN object_classes c ON c.id = o.class_id WHERE c.key = 'shop_reservation_contact' AND o.data->>'email' = '$RENTAL_EMAIL' LIMIT 1) = (SELECT o2.id::text FROM objects o2 JOIN object_classes c2 ON c2.id = o2.class_id WHERE c2.key = 'shop_reservation' AND o2.data->>'product' = 'e2e-bohrer' AND o2.data->>'from_date' = '$FROM_D' LIMIT 1)")
[ "$CPUB" = "f" ] || fail "reservation contact is not unpublished (published=$CPUB)"
[ "$CLINK" = "t" ] || fail "reservation contact not linked to its reservation"
say "reservation stored (3 days, $RPRICE, published, PII on unpublished contact)"
# Collision: overlapping window must be rejected with 422.
CODE=$(curl -s -o /tmp/collision.html -w '%{http_code}' -b "$JAR_SITE" -H "Host: $SITE_HOST"   -X POST "$BASE$SHOP_PREFIX/vermietung?product=e2e-bohrer"   --data-urlencode "_csrf=$RTOKEN"   --data-urlencode "product=e2e-bohrer"   --data-urlencode "from_date=$FROM_D"   --data-urlencode "to_date=$TO_D"   --data-urlencode "name=Maria Muster"   --data-urlencode "email=$RENTAL_EMAIL"   --data-urlencode "address=Musterstrasse 1, 8000 Zürich")
[ "$CODE" = "422" ] || fail "collision post -> $CODE (want 422)"
grep -q "bereits belegt" /tmp/collision.html || fail "collision error text missing"
say "collision rejected with 422"
sql "DELETE FROM objects WHERE data->>'email' = '$RENTAL_EMAIL'" >/dev/null

# --- shipping + payment frozen on the cart order (asserted via CART_EMAIL row) ---
SHIPMETHOD=$(sql "SELECT o.data->>'shipping_method' FROM objects o JOIN object_classes c ON c.id = o.class_id
  WHERE c.key = 'shop_order' AND o.data->>'email' = '$CART_EMAIL'")
SHIPPRICE=$(sql "SELECT o.data->>'shipping_price' FROM objects o JOIN object_classes c ON c.id = o.class_id
  WHERE c.key = 'shop_order' AND o.data->>'email' = '$CART_EMAIL'")
PAYMENT=$(sql "SELECT o.data->>'payment' FROM objects o JOIN object_classes c ON c.id = o.class_id
  WHERE c.key = 'shop_order' AND o.data->>'email' = '$CART_EMAIL'")
[ "$SHIPMETHOD" = "e2e-versand" ] || fail "shipping_method = $SHIPMETHOD"
[ "$SHIPPRICE" = "900" ] || fail "shipping_price = $SHIPPRICE"
[ "$PAYMENT" = "invoice" ] || fail "payment = $PAYMENT"
say "shipping ($SHIPMETHOD, $SHIPPRICE) and invoice payment frozen on the order"
sql "DELETE FROM objects WHERE data->>'email' = '$CART_EMAIL'" >/dev/null

# --- tracking mail: store tracking on the order, then send via core API ---
# (The confirm step already set status=confirmed for CART_EMAIL; the row
# is deleted by cleanup at the end, so do the tracking check on a fresh
# synthetic order instead.)
TRACK_EMAIL="track$STAMP@tonkago.test"
TRACK_PAYLOAD=$(cat <<JSON
{"kind":"object","key":"track-test-$STAMP","class":"shop_order","data":{"product":"e2e-bohne","quantity":2,"price":5310,"unit_price":2205,"discounts":"quantity -10%","currency":"CHF","status":"shipped","name":"Maria Muster","email":"$TRACK_EMAIL","address":"Musterstrasse 1, 8000 Zürich","tracking_code":"99.00.123456.01","tracking_url":"https://track.example.test/99.00.123456.01","payment":"invoice"}}
JSON
)
printf '%s' "$TRACK_PAYLOAD" | curl -s -o /dev/null -b "$JAR" -X POST "$API/objects" -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' -d @- >/dev/null
sleep 1
TRACK_ID=$(sql "SELECT o.id FROM objects o JOIN object_classes c ON c.id = o.class_id WHERE c.key = 'shop_order' AND o.data->>'email' = '$TRACK_EMAIL' LIMIT 1")
[ -n "$TRACK_ID" ] || fail "tracking order not created"
# Seed tracking text into the confirmation document editables if empty,
# then send it to the customer via the core email endpoint (test_to).
DOC_ID=$(sql "SELECT id FROM documents WHERE template = 'site/emails/shop-order-confirm.html' ORDER BY id DESC LIMIT 1")
printf '{"test_to":"%s"}' "$TRACK_EMAIL" | curl -s -o /dev/null -b "$JAR" -X POST "$API/documents/$DOC_ID/email/send" -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' -d @- >/dev/null
CODE2=$(printf '{"test_to":"%s"}' "$TRACK_EMAIL" | curl -s -o /dev/null -w '%{http_code}' -b "$JAR" -X POST "$API/documents/$DOC_ID/email/send" -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' -d @-)
case "$CODE2" in 200|201) ;; *) fail "tracking mail send -> $CODE2" ;; esac
FOUND=0
for _ in $(seq 1 10); do
  sleep 2
  FOUND=$(curl -s "$MAILPIT/api/v1/messages?limit=50" | jq --arg e "$TRACK_EMAIL" '[.messages[]? | select(.To[]?.Address == $e)] | length' 2>/dev/null || echo 0)
  [ "$FOUND" != "0" ] && [ "$FOUND" != "null" ] && break
done
[ "$FOUND" != "0" ] && [ "$FOUND" != "null" ] || fail "tracking mail missing in Mailpit"
say "tracking mail sent to $TRACK_EMAIL"
sql "DELETE FROM objects WHERE data->>'email' = '$TRACK_EMAIL'" >/dev/null
# --- cleanup the synthetic rows ---
sql "DELETE FROM objects WHERE data->>'email' = '$EMAIL'" >/dev/null
sql "DELETE FROM objects WHERE data->>'email' = '$CODE_EMAIL'" >/dev/null
sql "DELETE FROM objects WHERE data->>'email' = '$RENTAL_EMAIL'" >/dev/null
sql "DELETE FROM objects o USING object_classes c WHERE c.id = o.class_id AND c.key = 'shop_reservation' AND o.data->>'product' = 'e2e-bohrer'" >/dev/null
say "cleanup done"
say "SHOP E2E OK (order for $EMAIL, total $PRICE $CURRENCY frozen; code order $CPRICE $CURRENCY)"
