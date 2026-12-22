package translations

import (
	"bytes"
	"embed"
	"encoding/csv"
	"fmt"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/bundle"
)

//go:embed shop-*.csv
var Files embed.FS

// Messages holds the visitor texts of the shop forms: the English text of
// the code, followed by German, French, Italian and Spanish.
//
//go:embed messages.json
var Messages []byte

// Catalogs parses the embedded shop translation catalogs into the
// bundle provider shape (same CSV dialect as the core catalogs:
// domain;key;<texts...>, language from the file name shop-<lang>.csv).
func Catalogs() ([]bundle.TranslationCatalog, error) {
	entries, err := Files.ReadDir(".")
	if err != nil {
		return nil, fmt.Errorf("shop translations: %w", err)
	}
	catalogs := []bundle.TranslationCatalog{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".csv") {
			continue
		}
		data, err := Files.ReadFile(name)
		if err != nil {
			return nil, fmt.Errorf("shop translation %s: %w", name, err)
		}
		rows, err := parseCatalog(name, data)
		if err != nil {
			return nil, err
		}
		language := strings.TrimSuffix(strings.TrimPrefix(name, "shop-"), ".csv")
		catalog := bundle.TranslationCatalog{Domain: "shop"}
		for _, row := range rows {
			catalog.Rows = append(catalog.Rows, bundle.TranslationRow{
				Key: row.Key, Language: language, Text: row.Text,
			})
		}
		if len(catalog.Rows) > 0 {
			catalogs = append(catalogs, catalog)
		}
	}
	return catalogs, nil
}

type parsedRow struct {
	Key  string
	Text string
}

// parseCatalog reads one CSV catalog in the core dialect
// (header domain;key;<lang...>; rows domain;key;text...).
func parseCatalog(name string, data []byte) ([]parsedRow, error) {
	data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))
	reader := csv.NewReader(bytes.NewReader(data))
	reader.Comma = ';'
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("shop translation %s: %w", name, err)
	}
	if len(records) < 1 {
		return nil, fmt.Errorf("shop translation %s: empty", name)
	}
	keyIndex := 0
	textIndex := 2
	if len(records[0]) > 1 && records[0][1] == "key" {
		keyIndex = 1
	}
	rows := []parsedRow{}
	for _, record := range records[1:] {
		if len(record) <= textIndex {
			continue
		}
		key := strings.TrimSpace(record[keyIndex])
		text := strings.TrimSpace(record[textIndex])
		if key == "" || text == "" {
			continue
		}
		rows = append(rows, parsedRow{Key: key, Text: text})
	}
	return rows, nil
}
