package i18n

import (
	"embed"
	"encoding/json"
	"strings"
)

//go:embed locales/*.json
var localeFS embed.FS

const (
	LocaleZhCN = "zh-CN"
	LocaleEnUS = "en-US"
)

var catalogs = map[string]map[string]string{}

func init() {
	for _, loc := range []string{LocaleZhCN, LocaleEnUS} {
		raw, err := localeFS.ReadFile("locales/" + loc + ".json")
		if err != nil {
			panic("failed to load embedded locale " + loc + ": " + err.Error())
		}
		var dict map[string]string
		if err := json.Unmarshal(raw, &dict); err != nil {
			panic("failed to parse embedded locale " + loc + ": " + err.Error())
		}
		catalogs[loc] = dict
	}
}

// NormalizeLocale normalizes BCP-47 / POSIX tags to zh-CN or en-US, falling back to zh-CN.
func NormalizeLocale(tag string) string {
	clean := strings.ToLower(strings.TrimSpace(tag))
	if idx := strings.IndexAny(clean, ",;"); idx > 0 {
		clean = strings.TrimSpace(clean[:idx])
	}
	if strings.HasPrefix(clean, "en") {
		return LocaleEnUS
	}
	return LocaleZhCN
}

// T renders a localized message for key with `{placeholder}` replacements.
func T(locale, key string, params map[string]string) string {
	norm := NormalizeLocale(locale)
	msg, ok := catalogs[norm][key]
	if !ok {
		msg, ok = catalogs[LocaleZhCN][key]
		if !ok {
			msg = key
		}
	}
	for k, v := range params {
		msg = strings.ReplaceAll(msg, "{"+k+"}", v)
	}
	return msg
}

// ResolveLocalizedField extracts locale-specific value from a JSONB map with zh-CN and base fallback.
func ResolveLocalizedField(i18nMap map[string]string, locale, baseValue string) string {
	if len(i18nMap) == 0 {
		return baseValue
	}
	norm := NormalizeLocale(locale)
	if v := strings.TrimSpace(i18nMap[norm]); v != "" {
		return v
	}
	if v := strings.TrimSpace(i18nMap[LocaleZhCN]); v != "" {
		return v
	}
	return baseValue
}
