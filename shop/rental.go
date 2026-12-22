package shop

import (
	"context"
	"fmt"
	"log/slog"
	"net/mail"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/TonkaGo/TonkaGoCore/site"
)

const (
	classReservation        = "shop_reservation"
	classReservationContact = "shop_reservation_contact"
	reservationsFolder      = "/shop-reservierungen"
	productTypeRental       = "vermietung"
)

// rentalRates holds the resolved day/week prices of one rental
// product (minor units). Either rate may be absent; pricing falls
// back to the other one.
type rentalRates struct {
	Day      int64
	Week     int64
	HasDay   bool
	HasWeek  bool
	Currency string
}

func rentalRateKey(kind, currency string) []string {
	keys := []string{}
	if currency != DefaultCurrency {
		keys = append(keys, "price_"+kind+"_"+strings.ToLower(currency))
	}
	return append(keys, "price_"+kind)
}

// rentalPriceOf reads price_day[/price_day_<cur>] and
// price_week[/price_week_<cur>] from a rental product.
func rentalPriceOf(data map[string]any, currency string) (rentalRates, error) {
	if currency == "" {
		currency = DefaultCurrency
	}
	rates := rentalRates{Currency: currency}
	read := func(kind string) (int64, bool, error) {
		for _, key := range rentalRateKey(kind, currency) {
			if raw, ok := data[key]; ok {
				amount, err := parseMinorUnits(raw)
				if err != nil {
					return 0, false, fmt.Errorf("%s: %w", key, err)
				}
				return amount, true, nil
			}
		}
		return 0, false, nil
	}
	var err error
	rates.Day, rates.HasDay, err = read("day")
	if err != nil {
		return rates, err
	}
	rates.Week, rates.HasWeek, err = read("week")
	if err != nil {
		return rates, err
	}
	if !rates.HasDay && !rates.HasWeek {
		base, err := productPrice(data, currency)
		if err != nil {
			return rates, fmt.Errorf("no rental price stored")
		}
		rates.Day, rates.HasDay = base.Amount, true
	}
	return rates, nil
}

// rentalPrice computes the price for N rental days: full weeks at
// the week rate when available, the remainder at the day rate.
func rentalPrice(rates rentalRates, days int) Price {
	if days < 1 {
		days = 1
	}
	amount := int64(0)
	remaining := days
	if rates.HasWeek {
		weeks := remaining / 7
		amount += int64(weeks) * rates.Week
		remaining -= weeks * 7
	}
	if remaining > 0 {
		if !rates.HasDay && rates.HasWeek {
			amount += rates.Week
		} else {
			amount += int64(remaining) * rates.Day
		}
	}
	return Price{Amount: amount, Currency: rates.Currency}
}

// rentalDays counts the inclusive rental days between two dates
// (YYYY-MM-DD). Invalid input yields -1.
func rentalDays(from, to string) int {
	start, err1 := time.Parse("2006-01-02", from)
	end, err2 := time.Parse("2006-01-02", to)
	if err1 != nil || err2 != nil {
		return -1
	}
	days := int(end.Sub(start).Hours()/24) + 1
	if days < 1 {
		return -1
	}
	return days
}

// overlaps reports whether [from1,to1] and [from2,to2] share a day.
func overlaps(from1, to1, from2, to2 string) bool {
	return from1 <= to2 && from2 <= to1
}

// isRentalProduct reports product_type == vermietung.
func isRentalProduct(data map[string]any) bool {
	return stringField(data, "product_type", "") == productTypeRental
}

// reservationView is one stored reservation for templates/admin.
type reservationView struct {
	Object      site.Object
	Product     string
	Title       string
	From        string
	To          string
	Days        int
	Price       int64
	Currency    string
	PriceFormat string
	Status      string
	Name        string
	Email       string
}

// loadReservations reads the published reservations of one product.
// Only booked ones (confirmed by the shop and later) block a window: a
// request is an unconfirmed form post, and anyone could block a product
// with it. Cancelled and expired ones are in neither list.
func loadReservations(objects site.ObjectReader, productSlug string) (booked, requested []reservationView) {
	booked = []reservationView{}
	// Page through every reservation of the class: a pagination cap
	// would silently hide collisions beyond page one.
	for page := 1; ; page++ {
		paged, err := objects.List(context.Background(), site.ObjectFilter{
			ClassKey: classReservation, Page: page, PerPage: 200,
		})
		if err != nil {
			return booked, requested
		}
		for _, object := range paged.Items {
			if stringField(object.Data, "product", "") != productSlug {
				continue
			}
			status := stringField(object.Data, "status", "requested")
			if status == "cancelled" || status == "expired" {
				continue
			}
			amount := int64Field(object.Data, "price", 0)
			currency := stringField(object.Data, "currency", DefaultCurrency)
			view := reservationView{
				Object:      object,
				Product:     productSlug,
				Title:       displayTitle(object),
				From:        stringField(object.Data, "from_date", ""),
				To:          stringField(object.Data, "to_date", ""),
				Days:        rentalDays(stringField(object.Data, "from_date", ""), stringField(object.Data, "to_date", "")),
				Price:       amount,
				Currency:    currency,
				PriceFormat: Price{Amount: amount, Currency: currency}.String(),
				Status:      status,
				Name:        stringField(object.Data, "name", ""),
				Email:       stringField(object.Data, "email", ""),
			}
			if status == "requested" {
				requested = append(requested, view)
			} else {
				booked = append(booked, view)
			}
		}
		if len(paged.Items) < 200 {
			break
		}
	}
	return booked, requested
}

// windowTaken returns the first reservation that shares a day with the
// window.
func windowTaken(reservations []reservationView, from, to string) *reservationView {
	for i := range reservations {
		if overlaps(from, to, reservations[i].From, reservations[i].To) {
			return &reservations[i]
		}
	}
	return nil
}

// checkAvailability validates a window and returns the colliding
// reservation when the window is booked.
func checkAvailability(booked []reservationView, from, to string) (collision *reservationView, days int, err error) {
	days = rentalDays(from, to)
	if days < 1 {
		return nil, -1, fmt.Errorf("invalid rental window %s..%s", from, to)
	}
	if days > maxRentalDays {
		return nil, days, errRentalWindowTooLong
	}
	return windowTaken(booked, from, to), days, nil
}

// rentalPage is the availability widget: ?product=&from=&to=
// renders free/blocked without any writes (GET only).
func rentalPage(ctx context.Context, request site.DocumentRequest) (map[string]any, error) {
	slug := strings.TrimSpace(request.Query.Get("product"))
	from := strings.TrimSpace(request.Query.Get("from"))
	to := strings.TrimSpace(request.Query.Get("to"))
	data := map[string]any{"ProductSlug": slug, "From": from, "To": to}
	if slug == "" {
		return data, nil
	}
	object, err := request.Objects.ByPath(ctx, productsFolder+"/"+strings.Trim(slug, "/"))
	if err != nil {
		return nil, fmt.Errorf("load shop product: %w", err)
	}
	if object == nil || object.ClassKey != classProduct {
		return data, nil
	}
	// Visibility (Stufe 4): restricted rental products behave like
	// restricted sale products (anonymous shopper, optional
	// ?country= destination).
	visibleCountry := strings.ToUpper(strings.TrimSpace(request.Query.Get("country")))
	if !productVisibleFor(object.Data, visibleCountry, "", "") {
		return data, nil
	}
	data["Product"] = object
	data["Country"] = visibleCountry
	rates, ratesErr := rentalPriceOf(object.Data, currentCurrencyEnv())
	if ratesErr == nil {
		data["Rates"] = rates
		data["DayFormat"] = Price{Amount: rates.Day, Currency: rates.Currency}.String()
		if rates.HasWeek {
			data["WeekFormat"] = Price{Amount: rates.Week, Currency: rates.Currency}.String()
		}
	}
	booked, requested := loadReservations(request.Objects, slug)
	data["Reservations"] = booked
	if from != "" && to != "" {
		collision, days, availErr := checkAvailability(booked, from, to)
		if availErr != nil {
			data["InvalidWindow"] = true
		} else {
			data["Days"] = days
			data["Free"] = collision == nil
			data["Requested"] = collision == nil && windowTaken(requested, from, to) != nil
			if collision != nil {
				data["Collision"] = collision
			}
			if ratesErr == nil {
				data["PriceFormat"] = rentalPrice(rates, days).String()
			}
		}
	}
	return data, nil
}

type reservationInput struct {
	Slug     string
	From     string
	To       string
	Days     int
	Name     string
	Email    string
	Address  string
	Price    string
	Amount   int64
	Currency string
	Title    string
}

// reservationForm creates a published reservation object with the
// frozen rental price. A window that is already booked is a field error.
func reservationForm(ctx context.Context, request site.DocumentFormRequest) (site.FormResult, error) {
	errors := map[string]string{}
	input := &reservationInput{
		Slug:    strings.Trim(strings.TrimSpace(request.Values.Get("product")), "/"),
		From:    strings.TrimSpace(request.Values.Get("from_date")),
		To:      strings.TrimSpace(request.Values.Get("to_date")),
		Name:    strings.TrimSpace(request.Values.Get("name")),
		Email:   strings.TrimSpace(request.Values.Get("email")),
		Address: strings.TrimSpace(request.Values.Get("address")),
	}
	if input.Name == "" || utf8.RuneCountInString(input.Name) > 100 {
		errors["name"] = "Please enter a name with at most 100 characters."
	}
	address, err := mail.ParseAddress(input.Email)
	if err != nil || address.Address != input.Email || len(input.Email) > 254 {
		errors["email"] = "Please enter a valid email address."
	}
	if input.Address == "" || utf8.RuneCountInString(input.Address) > 500 {
		errors["address"] = "Please enter an address with at most 500 characters."
	}
	if input.Slug == "" {
		errors["product"] = "Please choose a product."
	}
	input.Days = rentalDays(input.From, input.To)
	if input.Days < 1 {
		errors["from_date"] = "Please enter a valid period (from, to)."
	}
	if len(errors) > 0 {
		return site.FormResult{Errors: errors}, nil
	}
	product, err := request.Objects.ByPath(ctx, productsFolder+"/"+input.Slug)
	if err != nil {
		return site.FormResult{}, fmt.Errorf("load shop product: %w", err)
	}
	if product == nil || product.ClassKey != classProduct || !isRentalProduct(product.Data) {
		return site.FormResult{Errors: map[string]string{"product": "Please choose an available rental product."}}, nil
	}
	// Visibility (Stufe 4): the same rule as on the rental page.
	country := strings.ToUpper(strings.TrimSpace(request.Values.Get("country")))
	if !productVisibleFor(product.Data, country, input.Email, customerForEmail(request.Objects, input.Email)) {
		return site.FormResult{Errors: map[string]string{"product": "Please choose an available rental product."}}, nil
	}
	booked, _ := loadReservations(request.Objects, input.Slug)
	collision, _, availErr := checkAvailability(booked, input.From, input.To)
	if isRentalWindowTooLong(availErr) {
		return site.FormResult{Errors: map[string]string{"from_date": "The period is too long (at most 90 days)."}}, nil
	}
	if availErr != nil {
		return site.FormResult{Errors: map[string]string{"from_date": "Please enter a valid period (from, to)."}}, nil
	}
	if collision != nil {
		return site.FormResult{Errors: map[string]string{
			"from_date": fmt.Sprintf("The period %s to %s is already booked.", collision.From, collision.To),
		}}, nil
	}
	rates, err := rentalPriceOf(product.Data, currentCurrencyEnv())
	if err != nil {
		return site.FormResult{Errors: map[string]string{"product": "This product has no rental price."}}, nil
	}
	price := rentalPrice(rates, input.Days)
	input.Amount = price.Amount
	input.Price = strconv.FormatInt(price.Amount, 10)
	input.Currency = price.Currency
	input.Title = displayTitle(*product)

	folder, err := request.Objects.EnsureFolder(ctx, reservationsFolder)
	if err != nil {
		return site.FormResult{}, fmt.Errorf("ensure reservations folder: %w", err)
	}
	key, err := request.Objects.UniqueKey(ctx, &folder, "reservierung")
	if err != nil {
		return site.FormResult{}, fmt.Errorf("reservation key: %w", err)
	}
	// The published reservation carries the window only: any theme
	// could render reservation objects, so customer PII lives on an
	// unpublished contact record.
	created, err := request.Objects.Create(ctx, site.NewObject{
		ParentID:  &folder,
		Key:       key,
		ClassKey:  classReservation,
		Published: true,
		Data: map[string]any{
			"product":   input.Slug,
			"title":     input.Title,
			"from_date": input.From,
			"to_date":   input.To,
			"days":      strconv.Itoa(input.Days),
			"price":     input.Price,
			"currency":  input.Currency,
			"status":    "requested",
		},
	})
	if err != nil {
		return site.FormResult{}, fmt.Errorf("create shop reservation: %w", err)
	}
	if _, err := request.Objects.Create(ctx, site.NewObject{
		ParentID:  &folder,
		Key:       key + "-kontakt",
		ClassKey:  classReservationContact,
		Published: false,
		Data: map[string]any{
			"reservation": strconv.FormatInt(created.ID, 10),
			"product":     input.Slug,
			"name":        input.Name,
			"email":       input.Email,
			"address":     input.Address,
		},
	}); err != nil {
		slog.ErrorContext(ctx, "shop reservation contact create failed", "error", err)
	}
	if err := sendReservationMail(ctx, request, created.ID, input); err != nil {
		slog.ErrorContext(ctx, "shop reservation mail failed", "error", err)
	}
	return site.FormResult{
		Redirect: request.RequestPath + "?product=" + url.QueryEscape(input.Slug) + "&reserved=1",
		Flash:    "Thank you! We have received your reservation request.",
	}, nil
}

func sendReservationMail(ctx context.Context, request site.DocumentFormRequest, reservationID int64, input *reservationInput) error {
	if request.Email == nil {
		return nil
	}
	documentID := orderDocumentID(request.Language)
	if documentID < 1 {
		return nil
	}
	if !mailAllowed(ctx, input.Email, "reservation", reservationID) {
		return nil
	}
	var bcc []string
	if operator := os.Getenv("TONKAGO_SHOP_BCC"); operator != "" {
		bcc = []string{operator}
	}
	_, err := request.Email.Send(ctx, site.EmailMessage{
		DocumentID: documentID,
		Recipients: []string{input.Email},
		Bcc:        bcc,
		Data: map[string]any{
			"Name": mailText(input.Name), "Product": input.Slug, "Title": input.Title,
			"From": input.From, "To": input.To, "Quantity": strconv.Itoa(input.Days),
			"Price":     Price{Amount: input.Amount, Currency: input.Currency}.String(),
			"UnitPrice": Price{Amount: input.Amount, Currency: input.Currency}.String(),
			"OrderID":   strconv.FormatInt(reservationID, 10),
			"CartItems": fmt.Sprintf(localizedFormat(request.Language, "%s (%s to %s, %d days)"), input.Title, input.From, input.To, input.Days),
		},
	})
	return err
}

// rentalPriceView is the price per day of a rental product.
func rentalPriceView(data map[string]any, currency string, rates map[string]map[string]float64) PriceView {
	day, ok := data["price_day"]
	if !ok {
		return priceViewIn(data, currency, rates)
	}
	daily := map[string]any{"price": day}
	if foreign, ok := data["price_day_"+strings.ToLower(currency)]; ok {
		daily["price_"+strings.ToLower(currency)] = foreign
	}
	return priceViewIn(daily, currency, rates)
}
