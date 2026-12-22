package shop

import (
	"context"
	"crypto/hmac"
	"encoding/base64"
	"fmt"
	"log/slog"
	"maps"
	"net/mail"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/TonkaGo/TonkaGoCore/site"
)

// Customers sign in with a link that the shop mails to them. There is no
// password to steal or forget. The link works once and for a short time;
// afterwards the signed flow cookie of the host names the customer record.
const (
	accountFlow   = "shop-account"
	loginLifetime = 20 * time.Minute
	maxWishes     = 100
)

// Account is the signed-in customer.
type Account struct {
	ID                 int64
	Email, Name, Group string
	Data               map[string]any
}

// accountOf reads the customer from the flows of a request.
func accountOf(flows map[string]site.FlowObject) *Account {
	flow, ok := flows[accountFlow]
	email := stringField(flow.Data, "email", "")
	if !ok || email == "" || !strings.HasPrefix(flow.Path, customersFolder+"/") || boolField(flow.Data, "login_blocked", false) {
		return nil
	}
	name := stringField(flow.Data, "name", "")
	if name == email {
		name = "" // a customer who has not ordered yet
	}
	return &Account{
		ID: flow.ID, Email: email, Name: name,
		Group: stringField(flow.Data, "group", ""), Data: flow.Data,
	}
}

func (a *Account) email() string {
	if a == nil {
		return ""
	}
	return a.Email
}

func (a *Account) group() string {
	if a == nil {
		return ""
	}
	return a.Group
}

// owns reports whether the address is the proven one of the account.
func (a *Account) owns(email string) bool {
	return a != nil && strings.EqualFold(a.Email, strings.TrimSpace(email))
}

func loginToken(email string, issued int64) string {
	return signPayload("shop-login-v1:" + strings.ToLower(email) + ":" + strconv.FormatInt(issued, 10))
}

// loginRequest is a valid sign-in link.
type loginRequest struct {
	Email  string
	Query  map[string]string // hidden fields of the form
	issued int64
}

func parseLogin(values url.Values) (loginRequest, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(values.Get("login"))
	issued, stampErr := strconv.ParseInt(values.Get("issued"), 10, 64)
	email := string(raw)
	want := loginToken(email, issued)
	if err != nil || stampErr != nil || email == "" || want == "" || !hmac.Equal([]byte(want), []byte(values.Get("token"))) {
		return loginRequest{}, false
	}
	if age := time.Since(time.Unix(issued, 0)); age > loginLifetime || age < -time.Minute {
		return loginRequest{}, false
	}
	return loginRequest{Email: email, issued: issued, Query: map[string]string{
		"login": values.Get("login"), "issued": values.Get("issued"), "token": values.Get("token"),
	}}, true
}

// accountPage shows the sign-in form or the account.
func accountPage(ctx context.Context, request site.DocumentRequest) (map[string]any, error) {
	privatePage(request)
	links := linksFor(ctx, request.SiteKey, request.Language)
	data := map[string]any{"Links": links, "Countries": shopCountryList(), "Account": nil}
	account := accountOf(request.Flows)
	if account == nil {
		if request.Query.Get("login") != "" {
			login, ok := parseLogin(request.Query)
			data["LoginExpired"] = !ok
			if ok {
				data["Login"] = login
			}
		}
		return data, nil
	}
	orders, err := ordersOf(ctx, request.Objects, account)
	if err != nil {
		return nil, err
	}
	rows := make([]AccountOrder, 0, len(orders))
	for i := range orders {
		view := viewOrder(&orders[i], request.Language)
		rows = append(rows, AccountOrder{
			Number: view.Number, Date: view.Date, Status: view.Status, Total: view.Total,
			// The address is proven, so the link may confirm.
			URL: links.Confirm + orderQuery(orders[i].ID, orderToken(linkConfirm, orders[i].ID, time.Now())),
		})
	}
	data["Account"], data["Orders"] = account, rows
	data["Wishes"] = wishedProducts(ctx, request, account)
	data["Fill"], data["NoFill"] = prefill(account), map[string]string{}
	return data, nil
}

// AccountOrder is one line of the order list.
type AccountOrder struct{ Number, Date, Status, Total, URL string }

// ordersOf lists the orders of an address, newest first.
func ordersOf(ctx context.Context, objects site.ObjectReader, account *Account) ([]site.Object, error) {
	orders, err := storedObjects(ctx, objects, classOrder, "email", account.Email)
	if err != nil {
		return nil, fmt.Errorf("orders of the account: %w", err)
	}
	if lower := strings.ToLower(account.Email); lower != account.Email {
		more, err := storedObjects(ctx, objects, classOrder, "email", lower)
		if err != nil {
			return nil, fmt.Errorf("orders of the account: %w", err)
		}
		orders = append(orders, more...)
	}
	slices.SortFunc(orders, func(a, b site.Object) int { return int(b.ID - a.ID) })
	return orders, nil
}

func accountForm(ctx context.Context, request site.DocumentFormRequest) (site.FormResult, error) {
	action := request.Values.Get("action")
	switch action {
	case "link":
		return sendLogin(ctx, request)
	case "login":
		return signIn(ctx, request)
	case "logout":
		return site.FormResult{Redirect: request.RequestPath, Flash: "You are signed out.", Flows: map[string]int64{accountFlow: 0}}, nil
	}
	account := accountOf(request.Flows)
	if account == nil {
		return site.FormResult{Errors: map[string]string{"email": "Please sign in again."}}, nil
	}
	switch action {
	case "profile":
		return saveProfile(ctx, request, account)
	case "wish":
		return toggleWish(ctx, request, account, request.RequestPath)
	}
	return site.FormResult{Redirect: request.RequestPath}, nil
}

func validEmail(text string) bool {
	address, err := mail.ParseAddress(text)
	return err == nil && address.Address == text && len(text) <= 254
}

// sendLogin mails the sign-in link. The answer is the same for every
// address, so nobody learns who is a customer.
func sendLogin(ctx context.Context, request site.DocumentFormRequest) (site.FormResult, error) {
	email := strings.TrimSpace(request.Values.Get("email"))
	if !validEmail(email) {
		return site.FormResult{Errors: map[string]string{"email": "Please enter a valid email address."}}, nil
	}
	document, ok := findPage(publishedPages(ctx), mailLogin, request.SiteKey, request.Language)
	issued := time.Now().Unix()
	token := loginToken(email, issued)
	link := absoluteLink(ctx, templateAccount, request.SiteKey, request.Language, "")
	if !ok || request.Email == nil || token == "" || link == "" {
		slog.ErrorContext(ctx, "shop: sign-in is not set up, use Shop > Setup and set "+cartEnv)
		return site.FormResult{Errors: map[string]string{"email": "Signing in is not possible at the moment."}}, nil
	}
	if mailAllowed(ctx, email, "login", 0) {
		query := url.Values{"login": {base64.RawURLEncoding.EncodeToString([]byte(email))}, "issued": {strconv.FormatInt(issued, 10)}, "token": {token}}
		if _, err := request.Email.Send(ctx, site.EmailMessage{
			DocumentID: document.ID, Recipients: []string{email},
			Data: map[string]any{"LoginLink": link + "?" + query.Encode(), "Minutes": strconv.Itoa(int(loginLifetime.Minutes()))},
		}); err != nil {
			return site.FormResult{}, fmt.Errorf("send sign-in link: %w", err)
		}
	}
	return site.FormResult{Redirect: request.RequestPath, Flash: "We have sent you an email with a link to sign in."}, nil
}

// signIn uses the link once. A new address gets a customer record now,
// because its owner has just proven it.
func signIn(ctx context.Context, request site.DocumentFormRequest) (site.FormResult, error) {
	expired := site.FormResult{Errors: map[string]string{"email": "This link has expired. Please request a new one."}}
	login, ok := parseLogin(request.Values)
	if !ok {
		return expired, nil
	}
	unlock, err := lockStore(ctx, "login:"+strings.ToLower(login.Email))
	if err != nil {
		return site.FormResult{}, err
	}
	defer unlock()
	customer, err := findCustomer(ctx, request.Objects, login.Email)
	if err == nil && customer == nil {
		customer, err = findCustomer(ctx, request.Objects, strings.ToLower(login.Email))
	}
	if err != nil {
		return site.FormResult{}, fmt.Errorf("sign in: %w", err)
	}
	now := strconv.FormatInt(time.Now().Unix(), 10)
	if customer == nil {
		folder, err := request.Objects.EnsureFolder(ctx, customersFolder)
		if err != nil {
			return site.FormResult{}, fmt.Errorf("sign in: %w", err)
		}
		key, err := request.Objects.UniqueKey(ctx, &folder, "kunde")
		if err != nil {
			return site.FormResult{}, fmt.Errorf("sign in: %w", err)
		}
		created, err := request.Objects.Create(ctx, site.NewObject{ParentID: &folder, Key: key, ClassKey: classCustomer, Data: map[string]any{
			// Name and address are required; they follow with the first order.
			"name": login.Email, "address": "-", "email": login.Email, "last_login": now,
		}})
		if err != nil {
			return site.FormResult{}, fmt.Errorf("sign in: %w", err)
		}
		return signedIn(request, created.ID), nil
	}
	// A link issued before the last sign-in was used or replaced.
	if last, ok := wholeField(customer.Data, "last_login"); ok && login.issued <= last {
		return expired, nil
	}
	if boolField(customer.Data, "login_blocked", false) {
		return site.FormResult{Errors: map[string]string{"email": "Signing in is not possible at the moment."}}, nil
	}
	data := maps.Clone(customer.Data)
	data["last_login"] = now
	if err := request.Objects.Update(ctx, customer.ID, data); err != nil {
		return site.FormResult{}, fmt.Errorf("sign in: %w", err)
	}
	return signedIn(request, customer.ID), nil
}

func signedIn(request site.DocumentFormRequest, id int64) site.FormResult {
	return site.FormResult{Redirect: request.RequestPath, Flash: "You are signed in.", Flows: map[string]int64{accountFlow: id}}
}

func saveProfile(ctx context.Context, request site.DocumentFormRequest, account *Account) (site.FormResult, error) {
	values, errors := request.Values, map[string]string{}
	name := strings.TrimSpace(values.Get("name"))
	if name == "" || utf8.RuneCountInString(name) > 100 {
		errors["name"] = "Please enter a name with at most 100 characters."
	}
	changes := map[string]any{"name": name}
	for field, limit := range map[string]int{"company": 100, "phone": 40} {
		text := strings.TrimSpace(values.Get(field))
		if utf8.RuneCountInString(text) > limit {
			errors[field] = fmt.Sprintf("Please enter at most %d characters.", limit)
		}
		changes[field] = text
	}
	for prefix, field := range map[string]string{"address": "address", "billing": "billing_address"} {
		address := addressFromValues(values, prefix)
		if prefix == "billing" && address.Country != "" && address.Street+address.PostalBox+address.Zip+address.City == "" {
			address = AddressParts{} // only the preselected country
		}
		validateAddress(address, prefix, prefix == "address", errors)
		for _, part := range []string{"_street", "_house_number", "_postal_box", "_zip", "_city", "_country"} {
			changes[prefix+part] = nil
		}
		maps.Copy(changes, address.data(prefix))
		changes[field] = address.String()
	}
	if len(errors) > 0 {
		return site.FormResult{Errors: errors}, nil
	}
	if err := changeAccount(ctx, request.Objects, account.ID, func(data map[string]any) { maps.Copy(data, changes) }); err != nil {
		return site.FormResult{}, err
	}
	return site.FormResult{Redirect: request.RequestPath, Flash: "Your details are saved."}, nil
}

// changeAccount edits the stored customer record.
func changeAccount(ctx context.Context, objects site.FormObjects, id int64, change func(map[string]any)) error {
	unlock, err := lockStore(ctx, "customer:"+strconv.FormatInt(id, 10))
	if err != nil {
		return err
	}
	defer unlock()
	customer, err := storedObject(ctx, objects, id)
	if err != nil || customer == nil || customer.ClassKey != classCustomer {
		return fmt.Errorf("shop customer %d is not readable: %w", id, err)
	}
	data := maps.Clone(customer.Data)
	change(data)
	for key, value := range data {
		if value == nil || strings.HasSuffix(key, "_country") && value == "" {
			delete(data, key)
		}
	}
	if err := objects.Update(ctx, id, data); err != nil {
		return fmt.Errorf("save shop customer: %w", err)
	}
	return nil
}

// Wish list: one product path per line in the customer record.

func wishes(account *Account) []string {
	if account == nil {
		return nil
	}
	return strings.Fields(stringField(account.Data, "wishlist", ""))
}

func wishedProducts(ctx context.Context, request site.DocumentRequest, account *Account) []ProductView {
	views := []ProductView{}
	rates, discounts := exchangeRates(request.Objects), loadDiscounts(request.Objects)
	for _, slug := range wishes(account) {
		object, err := request.Objects.ByPath(ctx, productsFolder+"/"+slug)
		if err != nil || object == nil || object.ClassKey != classProduct || !productVisibleFor(object.Data, "", account.Email, account.Group) {
			continue
		}
		views = append(views, ProductView{
			Object: *object, Image: productImage(request, object.Data), Type: stringField(object.Data, "product_type", ""),
			Price: catalogPrice(object.Data, defaultShopCurrency(), rates, discounts, account.Email, account.Group),
		})
	}
	return views
}

// accountAction handles the wish list and the reviews on a product page.
func accountAction(ctx context.Context, request site.DocumentFormRequest, action, product string) (site.FormResult, error) {
	account := accountOf(request.Flows)
	if account == nil {
		target := linksFor(ctx, request.SiteKey, request.Language).Account
		if target == "" {
			target = request.RequestPath
		}
		return site.FormResult{Redirect: target, Flash: "Please sign in first."}, nil
	}
	back := request.RequestPath + "?product=" + url.QueryEscape(product)
	if action == "wish" {
		return toggleWish(ctx, request, account, back)
	}
	result, err := writeReview(ctx, request, account, product)
	if err == nil && len(result.Errors) == 0 {
		result.Redirect = back
	}
	return result, err
}

// toggleWish adds a product to the list or removes it.
func toggleWish(ctx context.Context, request site.DocumentFormRequest, account *Account, back string) (site.FormResult, error) {
	slug := strings.Trim(strings.TrimSpace(request.Values.Get("product")), "/")
	object, err := request.Objects.ByPath(ctx, productsFolder+"/"+slug)
	if err != nil {
		return site.FormResult{}, fmt.Errorf("load shop product: %w", err)
	}
	flash := "Removed from your wish list."
	full := false
	err = changeAccount(ctx, request.Objects, account.ID, func(data map[string]any) {
		list := strings.Fields(stringField(data, "wishlist", ""))
		if index := slices.Index(list, slug); index >= 0 {
			list = slices.Delete(list, index, index+1)
		} else if full = len(list) >= maxWishes; !full && object != nil && object.ClassKey == classProduct && !strings.ContainsAny(slug, " \n") {
			list, flash = append(list, slug), "Added to your wish list."
		}
		data["wishlist"] = strings.Join(list, "\n")
	})
	if err != nil {
		return site.FormResult{}, err
	}
	if full {
		flash = "Your wish list is full."
	}
	return site.FormResult{Redirect: back, Flash: flash}, nil
}

// prefill are the stored details of the account for the checkout form.
func prefill(account *Account) map[string]string {
	values := map[string]string{}
	if account == nil {
		return values
	}
	values["email"] = account.Email
	values["name"] = account.Name
	for _, field := range []string{"company", "phone"} {
		values[field] = stringField(account.Data, field, "")
	}
	for _, prefix := range []string{"address", "billing"} {
		for field, value := range addressFromData(account.Data, prefix).data(prefix) {
			values[field], _ = value.(string)
		}
	}
	return values
}
