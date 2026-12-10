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
for name,typ in [('unit_price','number'),('discounts','input'),('code','input'),('currency','input')]:
    if name not in names:
        new={'name':name,'type':typ}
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
for def in \
  '{"key":"shop_category","name":"ShopCategory","definition":{"fields":[{"name":"title","type":"input","required":true},{"name":"description","type":"textarea"}]}}' \
  '{"key":"shop_product","name":"ShopProdukt","definition":{"fields":[{"name":"title","type":"input","localized":true,"required":true},{"name":"description","type":"textarea"},{"name":"prices","type":"number","required":true},{"name":"stock","type":"number","required":true},{"name":"images","type":"assets"},{"name":"active","type":"checkbox"},{"name":"product_type","type":"select","options":["kauf","vermietung"],"required":true},{"name":"categories","type":"multiselect"}]}}' \
  '{"key":"shop_variant","name":"ShopVariant","definition":{"fields":[{"name":"sku","type":"input","required":true},{"name":"title","type":"input","required":true},{"name":"prices","type":"number"},{"name":"stock","type":"number"},{"name":"ean","type":"input"},{"name":"active","type":"checkbox"}]}}' \
  '{"key":"shop_discount","name":"ShopDiscount","definition":{"fields":[{"name":"kind","type":"select","options":["quantity","period","code"],"required":true},{"name":"percent","type":"number","required":true},{"name":"min_quantity","type":"number"},{"name":"valid_from","type":"date"},{"name":"valid_to","type":"date"},{"name":"code","type":"input"},{"name":"active","type":"checkbox","required":true}]}}' \
  '{"key":"shop_order","name":"ShopBestellung","definition":{"fields":[{"name":"product","type":"input","required":true},{"name":"quantity","type":"number","required":true},{"name":"price","type":"number"},{"name":"unit_price","type":"number"},{"name":"discounts","type":"input"},{"name":"code","type":"input"},{"name":"currency","type":"input"},{"name":"status","type":"select","options":["open","requested","confirmed","paid","shipped","cancelled","refunded"]},{"name":"name","type":"input","required":true},{"name":"email","type":"email","required":true},{"name":"address","type":"textarea","required":true}]}}'; do
  curl -s -o /dev/null -b "$JAR" -X POST "$API/classes" -H "X-CSRF-Token: $CSRF" \
    -H 'Content-Type: application/json' -d "$def"
done
say "shop classes ensured"

# --- objects idempotent (create, publish) ---
ensure_object() {
  local payload=$1 id version
  id=$(curl -s -b "$JAR" -X POST "$API/objects" -H "X-CSRF-Token: $CSRF" \
    -H 'Content-Type: application/json' -d "$payload" | jq -r '.id // empty')
  if [ -n "$id" ] && [ "$id" != "null" ]; then
    # Publish needs the base version of the object (optimistic locking).
    version=$(curl -s -b "$JAR" "$API/objects/$id" | jq -r '.version // 0')
    curl -s -o /dev/null -b "$JAR" -X POST "$API/objects/$id/publish" \
      -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
      -d "{\"base_version\":$version}"
  fi
}
ensure_object '{"kind":"object","key":"e2e-bohnen","class":"shop_category","data":{"title":"Kaffeebohnen"},"published":false}'
ensure_object '{"kind":"object","key":"e2e-bohne","class":"shop_product","data":{"title":{"de":"E2E Tonka-Bohne"},"description":"E2E Produkt.","price":2450,"stock":25,"active":true,"product_type":"kauf","categories":"e2e-bohnen"},"published":false}'
# quantity discount: 10% from 2 pieces
ensure_object '{"kind":"object","key":"e2e-rabatt","class":"shop_discount","data":{"kind":"quantity","percent":10,"min_quantity":2,"active":true},"published":true}'
ensure_object '{"kind":"object","key":"e2e-code-rabatt","class":"shop_discount","data":{"kind":"code","percent":20,"code":"TONKA20","active":true},"published":true}'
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
say "objects ensured"

# --- templates in the theme (the container serves the skeleton theme) ---
SKELETON_TEMPLATES=/var/www/skeleton/templates/site
cp -f /var/www/TonkaGoShop/templates/site/pages/*.html "$SKELETON_TEMPLATES/pages/" 2>/dev/null || true
cp -f /var/www/TonkaGoShop/templates/site/emails/*.html "$SKELETON_TEMPLATES/emails/" 2>/dev/null || true
say "shop templates copied to the theme"

# --- shop pages idempotent (inside the site tree) ---
for entry in "shop:site/pages/shop-catalog.html:Shop" "shop/produkt:site/pages/shop-product.html:Produkt" "shop/bestellung:site/pages/shop-checkout.html:Bestellung"; do
  path="${entry%%:*}"; rest="${entry#*:}"; tpl="${rest%%:*}"
  curl -s -o /dev/null -b "$JAR" -X POST "$API/documents" -H "X-CSRF-Token: $CSRF" \
    -H 'Content-Type: application/json' \
    -d "{\"site_id\":1,\"key\":\"${path##*/}\",\"path\":\"/$path\",\"type\":\"page\",\"template\":\"$tpl\"}" || true
done
for path in shop shop/produkt shop/bestellung; do
  ID=$(sql "SELECT id FROM documents WHERE path = '/$path' LIMIT 1")
  [ -n "$ID" ] && curl -s -o /dev/null -b "$JAR" -X POST "$API/documents/$ID/publish" \
    -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' -d '{}'
done
say "shop pages published"

sleep 2

# --- catalog: product with resolved price ---
CATALOG=$(curl -s -H "Host: $SITE_HOST" "$BASE/shop")
echo "$CATALOG" | grep -q "E2E Tonka-Bohne" || fail "catalog missing the product"
echo "$CATALOG" | grep -q "CHF 24.50" || fail "catalog missing CHF 24.50"
say "catalog renders product with CHF 24.50"

# --- category filter ---
CATEGORY=$(curl -s -H "Host: $SITE_HOST" "$BASE/shop?category=e2e-bohnen")
echo "$CATEGORY" | grep -q "E2E Tonka-Bohne" || fail "category filter lost the product"
say "category filter works"

# --- product page ---
PRODUCT=$(curl -s -H "Host: $SITE_HOST" "$BASE/shop/produkt?product=e2e-bohne")
echo "$PRODUCT" | grep -q "CHF 24.50" || fail "product page missing price"
say "product page renders price"

# --- checkout GET issues the CSRF token ---
curl -s -c "$JAR_SITE" -H "Host: $SITE_HOST" "$BASE/shop/bestellung?product=e2e-bohne" > /tmp/shop-checkout.html
TOKEN=$(grep -o 'name="_csrf" value="[^"]*' /tmp/shop-checkout.html | cut -d'"' -f4)
[ -n "$TOKEN" ] || fail "no csrf token on the checkout page"

# --- checkout POST (2 pieces) ---
CODE=$(curl -s -o /dev/null -w '%{http_code}' -b "$JAR_SITE" -H "Host: $SITE_HOST" \
  -X POST "$BASE/shop/bestellung?product=e2e-bohne" \
  --data-urlencode "_csrf=$TOKEN" \
  --data-urlencode "product=e2e-bohne" \
  --data-urlencode "quantity=2" \
  --data-urlencode "name=Maria Muster" \
  --data-urlencode "email=$EMAIL" \
  --data-urlencode "address=Musterstrasse 1, 8000 Zürich")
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
PRICE=$(sql "SELECT o.data->>'price' FROM objects o JOIN object_classes c ON c.id = o.class_id
  WHERE c.key = 'shop_order' AND o.data->>'email' = '$EMAIL'")
CURRENCY=$(sql "SELECT o.data->>'currency' FROM objects o JOIN object_classes c ON c.id = o.class_id
  WHERE c.key = 'shop_order' AND o.data->>'email' = '$EMAIL'")
# 2 pieces at 2450 with the 10% quantity discount: unit 2205, total 4410.
[ "$PRICE" = "4410" ] || fail "frozen discounted total = $PRICE"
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
curl -s -c "$JAR_SITE" -H "Host: $SITE_HOST" "$BASE/shop/bestellung?product=e2e-bohne" > /tmp/shop-checkout2.html
TOKEN2=$(grep -o 'name="_csrf" value="[^"]*' /tmp/shop-checkout2.html | cut -d'"' -f4)
[ -n "$TOKEN2" ] || fail "no csrf token for the code checkout"
CODE_EMAIL="code$STAMP@tonkago.test"
CODE=$(curl -s -o /dev/null -w '%{http_code}' -b "$JAR_SITE" -H "Host: $SITE_HOST" \
  -X POST "$BASE/shop/bestellung?product=e2e-bohne" \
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
[ "$CPRICE" = "1960" ] || fail "code-discount total = $CPRICE"
[ "$CCODE" = "tonka20" ] || fail "stored code = $CCODE"
echo "$CDISCOUNTS" | grep -q "code -20%" || fail "code discounts breakdown = $CDISCOUNTS"
say "code discount order stored (total $CPRICE $CURRENCY, code $CCODE)"

# --- cleanup the synthetic rows ---
sql "DELETE FROM objects WHERE data->>'email' = '$EMAIL'" >/dev/null
sql "DELETE FROM objects WHERE data->>'email' = '$CODE_EMAIL'" >/dev/null
say "cleanup done"
say "SHOP E2E OK (order for $EMAIL, total $PRICE $CURRENCY frozen; code order $CPRICE $CURRENCY)"
