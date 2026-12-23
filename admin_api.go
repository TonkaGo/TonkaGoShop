package tonkagoshop

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoShop/shop"
)

// serveAPI answers the admin script. The host has checked the session, the
// CSRF token of writes and the permission; the setup works with the rights
// of the caller and needs an administrator, because it changes classes.
func serveAPI(w http.ResponseWriter, r *http.Request, caller bundle.Access, known bool, name string) {
	w.Header().Set("Cache-Control", "private, no-store")
	if !known {
		apiFailure(w, r, bundle.ErrForbidden)
		return
	}
	ctx := r.Context()
	switch r.Method + " " + name {
	case "GET summary":
		summary, err := shop.ReadSummary(ctx)
		apiAnswer(w, r, summary, err)
	case "GET stock":
		levels, err := shop.StockLevels(ctx)
		apiAnswer(w, r, map[string]any{"stock": levels}, err)
	case "POST stock":
		var input struct {
			Product   string `json:"product"`
			Location  int64  `json:"location"`
			Available int64  `json:"available"`
		}
		if !readJSON(w, r, &input) {
			return
		}
		if input.Available < 0 || input.Available > 1_000_000 {
			apiFailure(w, r, bundle.ErrInvalid)
			return
		}
		apiAnswer(w, r, map[string]any{}, shop.SetAvailableAt(ctx, strings.Trim(input.Product, "/"), input.Location, input.Available))
	case "GET gateways":
		apiAnswer(w, r, map[string]any{"methods": shop.GatewayMethods()}, nil)
	case "GET features":
		apiAnswer(w, r, map[string]any{"features": translatedFeatures(r)}, nil)
	case "POST features":
		var input struct {
			Features map[string]bool `json:"features"`
		}
		if !readJSON(w, r, &input) {
			return
		}
		err := shop.SaveFeatures(ctx, input.Features)
		if err == nil {
			slog.InfoContext(ctx, "shop features changed", "features", input.Features)
		}
		apiAnswer(w, r, map[string]any{"features": translatedFeatures(r)}, err)
	case "GET voucher-code":
		apiAnswer(w, r, map[string]string{"code": shop.NewVoucherCode()}, nil)
	case "GET setup", "POST setup":
		if !caller.IsAdmin() {
			apiFailure(w, r, bundle.ErrForbidden)
			return
		}
		setup, err := shop.NewSetup(ctx, caller)
		if err != nil {
			apiFailure(w, r, err)
			return
		}
		if r.Method == http.MethodPost && !runSetup(w, r, setup) {
			return
		}
		status, err := setup.Status(ctx)
		for _, language := range status.Languages {
			for i := range language.Pages {
				language.Pages[i].Name = bundle.Translator(r)(language.Pages[i].Name)
			}
		}
		apiAnswer(w, r, status, err)
	default:
		http.NotFound(w, r)
	}
}

func translatedFeatures(r *http.Request) []shop.Feature {
	t, list := bundle.Translator(r), shop.Features()
	for i := range list {
		list[i].Label, list[i].Hint = t(list[i].Label), t(list[i].Hint)
	}
	return list
}

func runSetup(w http.ResponseWriter, r *http.Request, setup *shop.Setup) bool {
	var input struct {
		Action string `json:"action"`
	}
	if !readJSON(w, r, &input) {
		return false
	}
	var err error
	switch input.Action {
	case "install":
		err = setup.Install(r.Context())
	case "remove-pages":
		err = setup.RemovePages(r.Context())
	default:
		err = bundle.ErrInvalid
	}
	if err != nil {
		apiFailure(w, r, err)
		return false
	}
	slog.InfoContext(r.Context(), "shop setup", "operation", input.Action)
	return true
}

func readJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		apiFailure(w, r, bundle.ErrInvalid)
		return false
	}
	return true
}

func apiAnswer(w http.ResponseWriter, r *http.Request, value any, err error) {
	if err != nil {
		apiFailure(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(value)
}

// apiFailure names problems the operator can solve and keeps the rest in
// the server log.
func apiFailure(w http.ResponseWriter, r *http.Request, err error) {
	t := bundle.Translator(r)
	var setup *shop.SetupError
	status, message := http.StatusInternalServerError, t("The request failed. See the error log.")
	switch {
	case errors.As(err, &setup):
		status, message = http.StatusConflict, fmt.Sprintf(t(setup.Text), setup.Args...)
	case errors.Is(err, bundle.ErrForbidden):
		status, message = http.StatusForbidden, t("Access denied.")
	case errors.Is(err, bundle.ErrNotFound):
		status, message = http.StatusNotFound, t("The entry no longer exists.")
	case errors.Is(err, bundle.ErrInvalid):
		status, message = http.StatusUnprocessableEntity, t("Please check the input.")
	case errors.Is(err, bundle.ErrConflict):
		status, message = http.StatusConflict, t("The entry was changed in the meantime or is in use.")
	default:
		slog.ErrorContext(r.Context(), "shop admin request failed", "error", err)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"message": message}})
}
