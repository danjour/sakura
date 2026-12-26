//go:build windows

package dictation

import (
	"sakura/internal/i18n"
)

func SystemLanguage() string {
	return i18n.LanguageFromLocale(i18n.OSPreferredLanguage())
}
