package shop

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/TonkaGo/TonkaGoCore/site"
)

// A review comes from a signed-in customer who bought the product. It
// appears when the operator publishes the object.
const (
	classReview   = "shop_review"
	reviewsFolder = "/shop-bewertungen"
)

// ReviewView is a published review.
type ReviewView struct {
	Rating                  int
	Title, Text, Name, Date string
	Stars                   string
}

// Rating sums up the reviews of a product.
type Rating struct {
	Count   int
	Average string // "4.5"
	Stars   string
}

func stars(rating int) string {
	rating = min(max(rating, 0), 5)
	return strings.Repeat("★", rating) + strings.Repeat("☆", 5-rating)
}

func productReviews(ctx context.Context, objects site.ObjectReader, slug string) ([]ReviewView, Rating) {
	views, total := []ReviewView{}, 0
	if !FeatureEnabled(FeatureReviews) {
		return views, Rating{}
	}
	page, err := objects.List(ctx, site.ObjectFilter{
		ClassKey: classReview, PerPage: 100, Fields: []site.ObjectCondition{{Field: "product", Value: slug}},
	})
	if err != nil {
		return views, Rating{}
	}
	for _, object := range page.Items {
		value, _ := wholeField(object.Data, "rating")
		if value < 1 || value > 5 {
			continue
		}
		total += int(value)
		views = append(views, ReviewView{
			Rating: int(value), Stars: stars(int(value)), Title: stringField(object.Data, "title", ""), Text: stringField(object.Data, "text", ""),
			Name: stringField(object.Data, "name", ""), Date: dayOf(stringField(object.Data, "date", "")),
		})
	}
	slices.SortStableFunc(views, func(a, b ReviewView) int { return strings.Compare(b.Date, a.Date) })
	if len(views) == 0 {
		return views, Rating{}
	}
	average := float64(total) / float64(len(views))
	return views, Rating{Count: len(views), Average: strconv.FormatFloat(average, 'f', 1, 64), Stars: stars(int(math.Round(average)))}
}

// mayReview reports whether the account bought the product and has not
// rated it yet.
func mayReview(ctx context.Context, objects site.ObjectReader, account *Account, slug string) (bool, error) {
	if account == nil || !FeatureEnabled(FeatureReviews) {
		return false, nil
	}
	written, err := storedObjects(ctx, objects, classReview, "email", account.Email)
	if err != nil {
		return false, err
	}
	if slices.ContainsFunc(written, func(review site.Object) bool { return stringField(review.Data, "product", "") == slug }) {
		return false, nil
	}
	orders, err := ordersOf(ctx, objects, account)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(orders, func(order site.Object) bool {
		status := stringField(order.Data, "status", "")
		return (status == "paid" || status == "shipped") && slices.ContainsFunc(orderItems(order.Data), func(item OrderItem) bool {
			return item.Product == slug || strings.HasPrefix(item.Product, slug+"/")
		})
	}), nil
}

// publicName shortens a name for the page: "Anna Beispiel" to "Anna B.".
func publicName(name string) string {
	parts := strings.Fields(name)
	if len(parts) == 0 {
		return ""
	}
	if last := []rune(parts[len(parts)-1]); len(parts) > 1 {
		return parts[0] + " " + string(last[0]) + "."
	}
	return parts[0]
}

func writeReview(ctx context.Context, request site.DocumentFormRequest, account *Account, slug string) (site.FormResult, error) {
	unlock, err := lockStore(ctx, "review:"+strings.ToLower(account.Email))
	if err != nil {
		return site.FormResult{}, err
	}
	defer unlock()
	allowed, err := mayReview(ctx, request.Objects, account, slug)
	if err != nil {
		return site.FormResult{}, fmt.Errorf("check review: %w", err)
	}
	if !allowed {
		return site.FormResult{Errors: map[string]string{"review": "You can rate a product once, after you have bought it."}}, nil
	}
	rating, _ := strconv.Atoi(request.Values.Get("rating"))
	title, text := strings.TrimSpace(request.Values.Get("title")), strings.TrimSpace(request.Values.Get("text"))
	switch {
	case rating < 1 || rating > 5:
		return site.FormResult{Errors: map[string]string{"review": "Please choose one to five stars."}}, nil
	case utf8.RuneCountInString(title) > 100 || utf8.RuneCountInString(text) > 2000:
		return site.FormResult{Errors: map[string]string{"review": "Please enter at most 2000 characters."}}, nil
	}
	name := account.Name
	if name == "" { // the account has no details yet: take them from an order
		orders, err := ordersOf(ctx, request.Objects, account)
		if err != nil {
			return site.FormResult{}, fmt.Errorf("review name: %w", err)
		}
		for _, order := range orders {
			name = cmp.Or(name, stringField(order.Data, "name", ""))
		}
	}
	_, err = storeNew(ctx, request.Objects, reviewsFolder, "bewertung", classReview, map[string]any{
		"product": slug, "rating": strconv.Itoa(rating), "title": title, "text": text,
		"name": publicName(name), "email": account.Email, "date": currentDay(),
	})
	if err != nil {
		return site.FormResult{}, fmt.Errorf("create review: %w", err)
	}
	return site.FormResult{Flash: "Thank you for your review. It appears after a check."}, nil
}
