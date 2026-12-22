package shop

import (
	"context"
	"log/slog"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The forms send mail to an address nobody has confirmed yet. The two
// rules here keep them from being used to write to other people.

const (
	recipientWindow = time.Hour
	recipientLimit  = 5
)

type recipientCounter struct {
	mu   sync.Mutex
	sent map[string][]time.Time
}

var recipients = recipientCounter{sent: map[string][]time.Time{}}

// allow counts one mail to an address; false when it got recipientLimit
// mails within the window.
func (c *recipientCounter) allow(address string, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, times := range c.sent {
		if now.Sub(times[len(times)-1]) > recipientWindow {
			delete(c.sent, key)
		}
	}
	address = strings.ToLower(strings.TrimSpace(address))
	var recent []time.Time
	for _, at := range c.sent[address] {
		if now.Sub(at) <= recipientWindow {
			recent = append(recent, at)
		}
	}
	if len(recent) >= recipientLimit {
		return false
	}
	c.sent[address] = append(recent, now)
	return true
}

// orderDocumentID is the email document for a visitor of a page in the
// language: TONKAGO_SHOP_ORDER_DOCUMENT_ID_<LANGUAGE>, otherwise
// TONKAGO_SHOP_ORDER_DOCUMENT_ID. 0 sends no mail.
func orderDocumentID(language string) int64 {
	name := "TONKAGO_SHOP_ORDER_DOCUMENT_ID"
	full := strings.ToUpper(strings.ReplaceAll(language, "-", "_"))
	base, _, _ := strings.Cut(full, "_")
	for _, suffix := range []string{"_" + full, "_" + base, ""} {
		if id, err := strconv.ParseInt(strings.TrimSpace(os.Getenv(name+suffix)), 10, 64); err == nil && id > 0 {
			return id
		}
	}
	return 0
}

// mailAllowed applies the limit per recipient and logs a skipped mail.
func mailAllowed(ctx context.Context, address, kind string, id int64) bool {
	if recipients.allow(address, time.Now()) {
		return true
	}
	slog.WarnContext(ctx, "shop mail skipped: too many mails to this recipient", "kind", kind, "id", id)
	return false
}

// mailLink finds text a mail program turns into a link.
var mailLink = regexp.MustCompile(`(?i)://|www\.|@|[a-z0-9-]{3,}\.[a-z]{2,}`)

// mailText is free text of the visitor for a mail to an unconfirmed
// address: empty when it contains a link. The order keeps the full text.
func mailText(text string) string {
	if mailLink.MatchString(text) {
		return ""
	}
	return strings.Join(strings.Fields(text), " ")
}
