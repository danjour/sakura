package providercatalog

import "strings"

var sakuraCredentialEnvVars = []string{"SAKURA_API_KEY"}

var notifySecretEnvVars = []string{"SAKURA_NOTIFY_WEBHOOK_URL"}

func SakuraCredentialEnvVars() []string {
	return append([]string(nil), sakuraCredentialEnvVars...)
}

func WithoutSakuraCredentials(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		key, _, _ := strings.Cut(kv, "=")
		if isSakuraCredentialEnvVar(key) || isNotifySecretEnvVar(key) {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func isSakuraCredentialEnvVar(key string) bool {
	for _, name := range sakuraCredentialEnvVars {
		if strings.EqualFold(strings.TrimSpace(key), name) {
			return true
		}
	}
	return false
}

func isNotifySecretEnvVar(key string) bool {
	for _, name := range notifySecretEnvVars {
		if strings.EqualFold(strings.TrimSpace(key), name) {
			return true
		}
	}
	return false
}
