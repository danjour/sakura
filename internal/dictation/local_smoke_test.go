package dictation

import (
	"context"
	"os"
	"testing"
)

func TestLocalTranscribeRealBinary(t *testing.T) {
	binary := os.Getenv("SAKURA_STT_TEST_BINARY")
	model := os.Getenv("SAKURA_STT_TEST_MODEL")
	wav := os.Getenv("SAKURA_STT_TEST_WAV")
	if binary == "" || model == "" || wav == "" {
		t.Skip("set SAKURA_STT_TEST_BINARY, SAKURA_STT_TEST_MODEL, SAKURA_STT_TEST_WAV to run the real-engine smoke test")
	}
	audio, err := os.ReadFile(wav)
	if err != nil {
		t.Fatalf("read wav: %v", err)
	}
	tr, err := NewLocalTranscriber(LocalConfig{Binary: binary, ModelPath: model})
	if err != nil {
		t.Fatalf("NewLocalTranscriber: %v", err)
	}
	text, err := tr.Transcribe(context.Background(), audio)
	if err != nil {
		t.Fatalf("Transcribe: %v", err)
	}
	if text == "" {
		t.Fatal("real engine returned an empty transcript")
	}
	t.Logf("transcript: %q", text)
}
