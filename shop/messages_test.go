package shop

import (
	"context"
	"slices"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/site"
)

func TestShopMessagesAreComplete(t *testing.T) {
	if len(messages()) == 0 {
		t.Fatal("messages.json is empty or invalid")
	}
	for key, row := range messages() {
		for i, text := range row {
			if text == "" || !slices.Equal(messageVerb.FindAllString(text, -1), messageVerb.FindAllString(key, -1)) {
				t.Errorf("%q (%s) = %q", key, messageLanguages[i], text)
			}
		}
	}
}

func TestFormTextsFollowThePageLanguage(t *testing.T) {
	form := localizedForm(func(context.Context, site.DocumentFormRequest) (site.FormResult, error) {
		return site.FormResult{
			Flash:  "Thank you! Your order is confirmed.",
			Errors: map[string]string{"from_date": "The period 2026-01-01 to 2026-01-05 is already booked.", "x": "Operator text"},
		}, nil
	})
	for language, want := range map[string][2]string{
		"de-CH": {"Danke! Deine Bestellung ist bestätigt.", "Der Zeitraum 2026-01-01 bis 2026-01-05 ist bereits belegt."},
		"fr":    {"Merci ! Votre commande est confirmée.", "La période du 2026-01-01 au 2026-01-05 est déjà réservée."},
		"en":    {"Thank you! Your order is confirmed.", "The period 2026-01-01 to 2026-01-05 is already booked."},
		"":      {"Thank you! Your order is confirmed.", "The period 2026-01-01 to 2026-01-05 is already booked."},
	} {
		result, err := form(context.Background(), site.DocumentFormRequest{Language: language})
		if err != nil || result.Flash != want[0] || result.Errors["from_date"] != want[1] || result.Errors["x"] != "Operator text" {
			t.Errorf("%q: %+v, %v", language, result, err)
		}
	}
	if got := localize("it", "Installments for CHF 90.00 in 3 monthly payments of CHF 30.00"); got != "Pagamento a rate di CHF 90.00 in 3 rate mensili da CHF 30.00" {
		t.Errorf("payment note = %q", got)
	}
}
