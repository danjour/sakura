// Package gateway names the endpoint of the built-in "sakura" catalog entry.
// No server is attached to it: the entry only backs profiles that bring their
// own base URL. The reserved host never resolves (RFC 2606), so a key can never
// leave for an unintended place.
package gateway

const (
	BaseURL              = "https://gateway.invalid/v1"
	ConversationIDHeader = "X-Sakura-Conversation-ID"
)
