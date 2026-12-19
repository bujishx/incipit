package locales

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

// TestEveryLanguageSaysEveryMessage verifies every locale file holds the exact
// set of source keys and is compiled into the zero-alloc lookup tables.
func TestEveryLanguageSaysEveryMessage(t *testing.T) {
	t.Parallel()
	keys := func(lang string) []string {
		data, err := os.ReadFile(lang + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(data, &m); err != nil {
			t.Fatalf("%s: %v", lang, err)
		}
		var out []string
		for k := range m {
			if !strings.HasPrefix(k, "@") {
				out = append(out, k)
			}
		}
		slices.Sort(out)
		return out
	}
	source := keys("en")
	langs := Languages()
	if len(langs) < 4 {
		t.Fatalf("expected all 4 languages in compiled catalog, got %v", langs)
	}
	for _, lang := range langs {
		if got := keys(lang); !slices.Equal(got, source) {
			t.Errorf("%s holds other messages than en", lang)
		}
		for _, key := range source {
			if !Has(key) {
				t.Errorf("%s: missing key %q in compiled catalog", lang, key)
			}
			if _, ok := FormatWith(lang, key, nil); !ok {
				t.Errorf("%s: FormatWith failed for %q", lang, key)
			}
		}
	}
}
