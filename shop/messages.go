package shop

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/TonkaGo/TonkaGoCore/site"
	"github.com/TonkaGo/TonkaGoShop/translations"
)

// The forms write their texts in English; visitors read them in the
// language of the page. translations/messages.json holds German, French,
// Italian and Spanish under the English text.
var messageLanguages = []string{"de", "fr", "it", "es"}

var messages = sync.OnceValue(func() map[string][4]string {
	rows := map[string][4]string{}
	if err := json.Unmarshal(translations.Messages, &rows); err != nil {
		return nil // the package tests catch a broken file
	}
	return rows
})

var messageVerb = regexp.MustCompile(`%[sd]`)

// messagePatterns match the texts that carry values.
var messagePatterns = sync.OnceValue(func() map[string]*regexp.Regexp {
	out := map[string]*regexp.Regexp{}
	for key := range messages() {
		if !messageVerb.MatchString(key) || strings.HasPrefix(key, "%s (") {
			continue
		}
		parts := messageVerb.Split(key, -1)
		for i := range parts {
			parts[i] = regexp.QuoteMeta(parts[i])
		}
		out[key] = regexp.MustCompile("^" + strings.Join(parts, "(.+?)") + "$")
	}
	return out
})

// localizedFormat returns the format string of a text with values.
func localizedFormat(language, key string) string {
	base, _, _ := strings.Cut(strings.ReplaceAll(strings.ToLower(language), "_", "-"), "-")
	if column := slices.Index(messageLanguages, base); column >= 0 {
		if row, ok := messages()[key]; ok {
			return row[column]
		}
	}
	return key
}

// localize translates a text of the shop. Other texts, such as labels
// that the operator entered, stay unchanged.
func localize(language, text string) string {
	if _, ok := messages()[text]; ok {
		return localizedFormat(language, text)
	}
	for key, pattern := range messagePatterns() {
		if values := pattern.FindStringSubmatch(text); values != nil {
			args := make([]any, len(values)-1)
			for i, value := range values[1:] {
				args[i] = value
			}
			return fmt.Sprintf(messageVerb.ReplaceAllString(localizedFormat(language, key), "%s"), args...)
		}
	}
	return text
}

type documentForm = func(context.Context, site.DocumentFormRequest) (site.FormResult, error)

// localizedForm translates the field errors and the flash message.
func localizedForm(form documentForm) documentForm {
	return func(ctx context.Context, request site.DocumentFormRequest) (site.FormResult, error) {
		result, err := form(ctx, request)
		result.Flash = localize(request.Language, result.Flash)
		if len(result.Errors) > 0 {
			result.Errors = maps.Clone(result.Errors)
			for field, text := range result.Errors {
				result.Errors[field] = localize(request.Language, text)
			}
		}
		return result, err
	}
}
