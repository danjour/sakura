package config

import "sakura/internal/redaction"

func redactSecrets(value string, knownSecrets ...string) string {
	return redaction.RedactString(value, redaction.Options{ExtraSecretValues: knownSecrets})
}
