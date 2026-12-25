package i18n

import (
	"regexp"
	"slices"
	"testing"
)

var placeholderRe = regexp.MustCompile(`\{[a-zA-Z0-9_]+\}`)

func TestLocaleCatalogParityAndPlaceholders(t *testing.T) {
	zh := catalogs[LocaleZhCN]
	en := catalogs[LocaleEnUS]
	if len(zh) == 0 || len(en) == 0 {
		t.Fatalf("locale catalogs must not be empty")
	}

	for k, zhVal := range zh {
		enVal, ok := en[k]
		if !ok {
			t.Errorf("missing key %q in en-US.json", k)
			continue
		}
		if zhVal == "" || enVal == "" {
			t.Errorf("empty translation for key %q", k)
		}
		zhVars := placeholderRe.FindAllString(zhVal, -1)
		enVars := placeholderRe.FindAllString(enVal, -1)
		slices.Sort(zhVars)
		slices.Sort(enVars)
		if !slices.Equal(zhVars, enVars) {
			t.Errorf("placeholder mismatch for key %q: zh=%v en=%v", k, zhVars, enVars)
		}
	}

	for k := range en {
		if _, ok := zh[k]; !ok {
			t.Errorf("extra key %q in en-US.json missing from zh-CN.json", k)
		}
	}
}
