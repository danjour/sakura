package tui

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// cdpFakeRequest is one command as the fake Chrome received it.
type cdpFakeRequest struct {
	ID     int64           `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

// cdpFakeURL serves handler as a fake CDP page target: it accepts the
// websocket and runs handler with the server end. Handler scripts run
// on the httptest goroutine, so they report through channels (or
// t.Errorf, which is goroutine-safe) and must return when the client
// disconnects.
func cdpFakeURL(t *testing.T, handler func(ctx context.Context, c *websocket.Conn)) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.CloseNow() }()
		handler(r.Context(), c)
	}))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

func cdpDialFake(t *testing.T, handler func(ctx context.Context, c *websocket.Conn)) *cdpClient {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client, err := dialCDP(ctx, cdpFakeURL(t, handler))
	if err != nil {
		t.Fatalf("dialCDP: %v", err)
	}
	t.Cleanup(client.close)
	return client
}

func cdpReadRequest(ctx context.Context, c *websocket.Conn) (cdpFakeRequest, error) {
	_, data, err := c.Read(ctx)
	if err != nil {
		return cdpFakeRequest{}, err
	}
	var req cdpFakeRequest
	if err := json.Unmarshal(data, &req); err != nil {
		return cdpFakeRequest{}, err
	}
	return req, nil
}

func cdpWriteJSON(ctx context.Context, c *websocket.Conn, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return c.Write(ctx, websocket.MessageText, data)
}

func cdpReplyResult(ctx context.Context, c *websocket.Conn, id int64, result any) error {
	return cdpWriteJSON(ctx, c, map[string]any{"id": id, "result": result})
}

// cdpCallCtx is the bounded context every test call uses so a broken
// client fails fast instead of hanging the suite.
func cdpCallCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func TestCDPCallResponse(t *testing.T) {
	seen := make(chan cdpFakeRequest, 2)
	client := cdpDialFake(t, func(ctx context.Context, c *websocket.Conn) {
		for {
			req, err := cdpReadRequest(ctx, c)
			if err != nil {
				return
			}
			seen <- req
			// An unrelated event ahead of the response must not
			// confuse dispatch.
			_ = cdpWriteJSON(ctx, c, map[string]any{
				"method": "Page.loadEventFired",
				"params": map[string]any{"timestamp": 1},
			})
			_ = cdpReplyResult(ctx, c, req.ID, map[string]any{"ok": true, "method": req.Method})
		}
	})

	raw, err := client.call(cdpCallCtx(t), "Page.navigate", map[string]any{"url": "https://example.invalid/"})
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	var result struct {
		OK     bool   `json:"ok"`
		Method string `json:"method"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("decode result %s: %v", raw, err)
	}
	if !result.OK || result.Method != "Page.navigate" {
		t.Fatalf("unexpected result: %s", raw)
	}
	first := <-seen
	var params struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(first.Params, &params); err != nil || params.URL != "https://example.invalid/" {
		t.Fatalf("server saw params %s (err %v)", first.Params, err)
	}

	// A second call reuses the connection with a fresh id.
	if _, err := client.call(cdpCallCtx(t), "Page.enable", nil); err != nil {
		t.Fatalf("second call: %v", err)
	}
	second := <-seen
	if second.ID == first.ID {
		t.Fatalf("call ids not unique: both %d", first.ID)
	}
	if len(second.Params) != 0 {
		t.Fatalf("nil params should be omitted, got %s", second.Params)
	}
}

func TestCDPCallError(t *testing.T) {
	client := cdpDialFake(t, func(ctx context.Context, c *websocket.Conn) {
		req, err := cdpReadRequest(ctx, c)
		if err != nil {
			return
		}
		_ = cdpWriteJSON(ctx, c, map[string]any{
			"id": req.ID,
			"error": map[string]any{
				"code":    -32601,
				"message": "'Nope.method' wasn't found",
			},
		})
		// Keep the connection open until the client goes away.
		_, _ = cdpReadRequest(ctx, c)
	})

	_, err := client.call(cdpCallCtx(t), "Nope.method", nil)
	if err == nil {
		t.Fatal("expected CDP error, got nil")
	}
	for _, want := range []string{"Nope.method", "wasn't found", "-32601"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
}

func TestCDPEvaluateString(t *testing.T) {
	seen := make(chan cdpFakeRequest, 1)
	client := cdpDialFake(t, func(ctx context.Context, c *websocket.Conn) {
		req, err := cdpReadRequest(ctx, c)
		if err != nil {
			return
		}
		seen <- req
		_ = cdpReplyResult(ctx, c, req.ID, map[string]any{
			"result": map[string]any{"type": "string", "value": "playing"},
		})
		_, _ = cdpReadRequest(ctx, c)
	})

	got, err := client.evaluate(cdpCallCtx(t), "document.title")
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if got != "playing" {
		t.Fatalf("evaluate = %q, want %q", got, "playing")
	}
	req := <-seen
	if req.Method != "Runtime.evaluate" {
		t.Fatalf("method = %q, want Runtime.evaluate", req.Method)
	}
	var params struct {
		Expression    string `json:"expression"`
		ReturnByValue bool   `json:"returnByValue"`
		AwaitPromise  bool   `json:"awaitPromise"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		t.Fatalf("decode params %s: %v", req.Params, err)
	}
	if params.Expression != "document.title" || !params.ReturnByValue || !params.AwaitPromise {
		t.Fatalf("unexpected evaluate params: %+v", params)
	}
}

func TestCDPEvaluateException(t *testing.T) {
	client := cdpDialFake(t, func(ctx context.Context, c *websocket.Conn) {
		req, err := cdpReadRequest(ctx, c)
		if err != nil {
			return
		}
		_ = cdpReplyResult(ctx, c, req.ID, map[string]any{
			"result": map[string]any{
				"type":        "object",
				"subtype":     "error",
				"description": "Error: boom\n    at <anonymous>:1:7",
			},
			"exceptionDetails": map[string]any{
				"exceptionId": 1,
				"text":        "Uncaught",
				"exception": map[string]any{
					"type":        "object",
					"subtype":     "error",
					"description": "Error: boom\n    at <anonymous>:1:7",
				},
			},
		})
		_, _ = cdpReadRequest(ctx, c)
	})

	_, err := client.evaluate(cdpCallCtx(t), "(() => { throw new Error('boom') })()")
	if err == nil {
		t.Fatal("expected exception error, got nil")
	}
	if !strings.Contains(err.Error(), "Error: boom") {
		t.Errorf("error %q does not contain the exception message", err)
	}
	if strings.Contains(err.Error(), "at <anonymous>") {
		t.Errorf("error %q leaks the JS stack", err)
	}
}

func TestCDPEvaluateUnexpectedType(t *testing.T) {
	client := cdpDialFake(t, func(ctx context.Context, c *websocket.Conn) {
		req, err := cdpReadRequest(ctx, c)
		if err != nil {
			return
		}
		_ = cdpReplyResult(ctx, c, req.ID, map[string]any{
			"result": map[string]any{"type": "number", "value": 42, "description": "42"},
		})
		_, _ = cdpReadRequest(ctx, c)
	})

	_, err := client.evaluate(cdpCallCtx(t), "40 + 2")
	if err == nil {
		t.Fatal("expected type error, got nil")
	}
	if !strings.Contains(err.Error(), "expected string") || !strings.Contains(err.Error(), "number") {
		t.Errorf("error %q does not explain the type mismatch", err)
	}
}

func TestCDPStartScreencastAck(t *testing.T) {
	// A real (tiny) JPEG, as Chrome would send base64-encoded.
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img.Set(x, y, color.RGBA{R: 255, A: 255})
		}
	}
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	jpegBytes := buf.Bytes()

	ackSeen := make(chan cdpFakeRequest, 1)
	startParams := make(chan json.RawMessage, 1)
	client := cdpDialFake(t, func(ctx context.Context, c *websocket.Conn) {
		// Page.enable, then Page.startScreencast.
		for i := 0; i < 2; i++ {
			req, err := cdpReadRequest(ctx, c)
			if err != nil {
				return
			}
			if req.Method == "Page.startScreencast" {
				startParams <- req.Params
			}
			_ = cdpReplyResult(ctx, c, req.ID, map[string]any{})
		}
		// Push one frame; Chrome would now wait for the ack.
		_ = cdpWriteJSON(ctx, c, map[string]any{
			"method": "Page.screencastFrame",
			"params": map[string]any{
				"data":      base64.StdEncoding.EncodeToString(jpegBytes),
				"sessionId": 42,
				"metadata":  map[string]any{"deviceWidth": 4, "deviceHeight": 4},
			},
		})
		ack, err := cdpReadRequest(ctx, c)
		if err != nil {
			return
		}
		ackSeen <- ack
		_ = cdpReplyResult(ctx, c, ack.ID, map[string]any{})
		_, _ = cdpReadRequest(ctx, c)
	})

	frames := make(chan []byte, 1)
	if err := client.startScreencast(cdpCallCtx(t), 360, 640, func(jpeg []byte) {
		frames <- jpeg
	}); err != nil {
		t.Fatalf("startScreencast: %v", err)
	}

	var params struct {
		Format        string `json:"format"`
		Quality       int    `json:"quality"`
		MaxWidth      int    `json:"maxWidth"`
		MaxHeight     int    `json:"maxHeight"`
		EveryNthFrame int    `json:"everyNthFrame"`
	}
	if err := json.Unmarshal(<-startParams, &params); err != nil {
		t.Fatalf("decode startScreencast params: %v", err)
	}
	if params.Format != "jpeg" || params.Quality != 80 ||
		params.MaxWidth != 360 || params.MaxHeight != 640 || params.EveryNthFrame != 2 {
		t.Fatalf("unexpected startScreencast params: %+v", params)
	}

	select {
	case frame := <-frames:
		if !bytes.Equal(frame, jpegBytes) {
			t.Fatalf("frame bytes differ: got %d bytes, want %d", len(frame), len(jpegBytes))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("onFrame was not called")
	}

	select {
	case ack := <-ackSeen:
		if ack.Method != "Page.screencastFrameAck" {
			t.Fatalf("ack method = %q, want Page.screencastFrameAck", ack.Method)
		}
		var ackParams struct {
			SessionID int64 `json:"sessionId"`
		}
		if err := json.Unmarshal(ack.Params, &ackParams); err != nil {
			t.Fatalf("decode ack params %s: %v", ack.Params, err)
		}
		if ackParams.SessionID != 42 {
			t.Fatalf("ack sessionId = %d, want 42", ackParams.SessionID)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("screencast frame was not acked")
	}
}

func TestCDPCloseUnblocksPendingCall(t *testing.T) {
	received := make(chan struct{}, 1)
	client := cdpDialFake(t, func(ctx context.Context, c *websocket.Conn) {
		if _, err := cdpReadRequest(ctx, c); err != nil {
			return
		}
		received <- struct{}{}
		// Never reply; block until the client disconnects.
		_, _ = cdpReadRequest(ctx, c)
	})

	callErr := make(chan error, 1)
	go func() {
		_, err := client.call(context.Background(), "Page.navigate", nil)
		callErr <- err
	}()
	<-received // the call is genuinely pending server-side
	client.close()

	select {
	case err := <-callErr:
		if err == nil {
			t.Fatal("pending call returned nil error after close")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("close did not unblock the pending call")
	}

	client.close() // idempotent
	if _, err := client.call(cdpCallCtx(t), "Page.enable", nil); err == nil {
		t.Fatal("call after close returned nil error")
	}
}

func TestCDPCallContextTimeout(t *testing.T) {
	client := cdpDialFake(t, func(ctx context.Context, c *websocket.Conn) {
		// First request: never reply (the client times out).
		if _, err := cdpReadRequest(ctx, c); err != nil {
			return
		}
		// Second request: reply normally, proving the timeout did
		// not poison the connection or leak the pending entry.
		req, err := cdpReadRequest(ctx, c)
		if err != nil {
			return
		}
		_ = cdpReplyResult(ctx, c, req.ID, map[string]any{"ok": true})
		_, _ = cdpReadRequest(ctx, c)
	})

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err := client.call(ctx, "Runtime.evaluate", nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("call error = %v, want context.DeadlineExceeded", err)
	}
	client.mu.Lock()
	pending := len(client.pending)
	client.mu.Unlock()
	if pending != 0 {
		t.Fatalf("timed-out call leaked %d pending entries", pending)
	}

	if _, err := client.call(cdpCallCtx(t), "Page.enable", nil); err != nil {
		t.Fatalf("call after timeout: %v", err)
	}
}

func TestDecodeTikTokJPEG(t *testing.T) {
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	img.Set(1, 1, color.RGBA{G: 200, A: 255})
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}

	decoded, err := decodeTikTokJPEG(buf.Bytes())
	if err != nil {
		t.Fatalf("decodeTikTokJPEG: %v", err)
	}
	if got := decoded.Bounds(); got.Dx() != 3 || got.Dy() != 2 {
		t.Fatalf("decoded bounds = %v, want 3x2", got)
	}

	for _, bad := range [][]byte{nil, {}, []byte("not a jpeg")} {
		if _, err := decodeTikTokJPEG(bad); err == nil {
			t.Errorf("decodeTikTokJPEG(%q) returned nil error", bad)
		}
	}
}

// tiktokTestImage builds an RGBA image from rows of colors.
func tiktokTestImage(rows [][]color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, len(rows[0]), len(rows)))
	for y, row := range rows {
		for x, c := range row {
			img.Set(x, y, c)
		}
	}
	return img
}

func TestTikTokFrameToRGB(t *testing.T) {
	red := color.RGBA{R: 255, A: 255}
	green := color.RGBA{G: 255, A: 255}
	blue := color.RGBA{B: 255, A: 255}
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}

	t.Run("nil and invalid dimensions", func(t *testing.T) {
		img := tiktokTestImage([][]color.RGBA{{red}})
		if got := tiktokFrameToRGB(nil, 2, 2); got != nil {
			t.Errorf("nil image: got %v, want nil", got)
		}
		for _, dims := range [][2]int{{0, 2}, {2, 0}, {-1, 2}, {2, -1}} {
			if got := tiktokFrameToRGB(img, dims[0], dims[1]); got != nil {
				t.Errorf("dims %v: got %v, want nil", dims, got)
			}
		}
	})

	t.Run("exact size identity", func(t *testing.T) {
		img := tiktokTestImage([][]color.RGBA{{red, green}, {blue, white}})
		got := tiktokFrameToRGB(img, 2, 2)
		want := []byte{
			255, 0, 0, 0, 255, 0,
			0, 0, 255, 255, 255, 255,
		}
		if !bytes.Equal(got, want) {
			t.Errorf("frame = %v, want %v", got, want)
		}
	})

	t.Run("wide source center-crops columns", func(t *testing.T) {
		// 4x2 -> 2x2 keeps the middle two columns.
		img := tiktokTestImage([][]color.RGBA{
			{red, green, blue, white},
			{red, green, blue, white},
		})
		got := tiktokFrameToRGB(img, 2, 2)
		want := []byte{
			0, 255, 0, 0, 0, 255,
			0, 255, 0, 0, 0, 255,
		}
		if !bytes.Equal(got, want) {
			t.Errorf("frame = %v, want %v", got, want)
		}
	})

	t.Run("tall source center-crops rows", func(t *testing.T) {
		// 2x4 -> 2x2 keeps the middle two rows.
		img := tiktokTestImage([][]color.RGBA{
			{red, red},
			{green, green},
			{blue, blue},
			{white, white},
		})
		got := tiktokFrameToRGB(img, 2, 2)
		want := []byte{
			0, 255, 0, 0, 255, 0,
			0, 0, 255, 0, 0, 255,
		}
		if !bytes.Equal(got, want) {
			t.Errorf("frame = %v, want %v", got, want)
		}
	})

	t.Run("upscale fills every pixel", func(t *testing.T) {
		img := tiktokTestImage([][]color.RGBA{{green}})
		got := tiktokFrameToRGB(img, 3, 2)
		if len(got) != 3*2*3 {
			t.Fatalf("frame len = %d, want %d", len(got), 3*2*3)
		}
		for i := 0; i < len(got); i += 3 {
			if got[i] != 0 || got[i+1] != 255 || got[i+2] != 0 {
				t.Fatalf("pixel %d = %v, want green", i/3, got[i:i+3])
			}
		}
	})

	t.Run("non-zero bounds origin", func(t *testing.T) {
		img := image.NewRGBA(image.Rect(5, 7, 7, 9))
		img.Set(5, 7, red)
		img.Set(6, 7, green)
		img.Set(5, 8, blue)
		img.Set(6, 8, white)
		got := tiktokFrameToRGB(img, 2, 2)
		want := []byte{
			255, 0, 0, 0, 255, 0,
			0, 0, 255, 255, 255, 255,
		}
		if !bytes.Equal(got, want) {
			t.Errorf("frame = %v, want %v", got, want)
		}
	})
}
