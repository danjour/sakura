package agent

import (
	"strings"

	"sakura/internal/sakuraruntime"
)

type interleaveStage struct {
	options *Options
	turn    *turnState
}

func (s *interleaveStage) drain() {
	if s.options.InterleaveMessages != nil {
		for _, message := range s.options.InterleaveMessages() {
			if message.Role != sakuraruntime.MessageRoleUser {
				continue
			}
			if strings.TrimSpace(message.Content) == "" {
				continue
			}
			s.turn.messages = append(s.turn.messages, message)
			s.options.HumanPrompt = appendHumanPrompt(s.options.HumanPrompt, message.Content)
		}
		s.turn.suffixFused = false
	}
	if s.options.SystemInterleave != nil {
		for _, message := range s.options.SystemInterleave() {
			if message.Role != sakuraruntime.MessageRoleUser {
				continue
			}
			if strings.TrimSpace(message.Content) == "" {
				continue
			}
			s.turn.messages = append(s.turn.messages, message)
		}
		s.turn.suffixFused = false
	}
}
