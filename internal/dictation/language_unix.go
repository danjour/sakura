//go:build !windows

package dictation

import (
	"os"

	"sakura/internal/i18n"
)

var localeEnv = os.Getenv

var osPreferredLanguage = i18n.OSPreferredLanguage

func SystemLanguage() string {
	return i18n.SystemLanguageFrom(localeEnv, osPreferredLanguage)
}
