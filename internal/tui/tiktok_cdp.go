package tui

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	xdraw "golang.org/x/image/draw"
)

// This file is the Chrome DevTools Protocol (CDP) client behind the
// /tiktok browser mode: it talks to a headless Chrome over its page
// websocket, evaluates small JS snippets (play/pause/state), and
// receives Page.screencastFrame JPEGs that are converted to the RGB24
// frames renderTikTokFrame already knows how to draw.
//
// It deliberately implements only the slice of CDP the panel needs:
// request/response calls dispatched by id, Runtime.evaluate returning
// a string, and the screencast event stream with its mandatory acks.
// Everything else Chrome sends (other events, responses to fire-and-
// forget acks) is ignored.

var errCDPClosed = errors.New("cdp client closed")

// cdpReadLimit bounds one websocket message. The websocket default
// (32 KiB) is far below a base64 screencast JPEG, so raise it well
// past any frame the small panel can ask for while still capping a
// misbehaving peer.
const cdpReadLimit = 16 << 20

// cdpResponse is one dispatched reply (or the terminal error) handed
// to a pending call.
type cdpResponse struct {
	result json.RawMessage
	err    error
}

type cdpPendingCall struct {
	method string
	ch     chan cdpResponse // buffered(1): dispatch/terminate never block
}

// cdpClient is a minimal CDP connection. call/evaluate/startScreencast
// are safe for concurrent use; writes are serialized and ids are
// allocated atomically. A single read-loop goroutine owns all reads
// and dispatches responses by id and screencast events to the frame
// handler.
type cdpClient struct {
	conn   *websocket.Conn
	nextID atomic.Int64

	writeMu sync.Mutex

	mu       sync.Mutex
	pending  map[int64]cdpPendingCall
	onFrame  func(jpeg []byte)
	termErr  error // first terminal error; set under mu by terminate
	termOnce sync.Once
	done     chan struct{} // closed by terminate

	closeOnce sync.Once
}

// dialCDP connects to a page target's webSocketDebuggerUrl and starts
// the read loop. The caller owns the client and must close it.
func dialCDP(ctx context.Context, wsURL string) (*cdpClient, error) {
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("cdp dial: %w", err)
	}
	conn.SetReadLimit(cdpReadLimit)
	c := &cdpClient{
		conn:    conn,
		pending: make(map[int64]cdpPendingCall),
		done:    make(chan struct{}),
	}
	go c.readLoop()
	return c, nil
}

// close shuts the websocket down and unblocks every pending call with
// an error. It is idempotent and safe on a nil receiver.
func (c *cdpClient) close() {
	if c == nil {
		return
	}
	c.closeOnce.Do(func() {
		// Unblock pending calls first so they never wait on the
		// websocket teardown; CloseNow then forces the read loop out
		// of its Read without a close handshake Chrome may not answer.
		c.terminate(errCDPClosed)
		_ = c.conn.CloseNow()
	})
}

// terminate records the first terminal error, fails every pending
// call with it, and closes done. Later calls fail fast with the same
// error instead of writing to a dead connection.
func (c *cdpClient) terminate(err error) {
	c.termOnce.Do(func() {
		c.mu.Lock()
		c.termErr = err
		pending := c.pending
		c.pending = make(map[int64]cdpPendingCall)
		c.onFrame = nil
		c.mu.Unlock()
		for _, p := range pending {
			p.ch <- cdpResponse{err: err}
		}
		close(c.done)
	})
}

// cdpRequest is the wire envelope for one command. Params is omitted
// entirely when nil (several CDP methods take no params).
type cdpRequest struct {
	ID     int64  `json:"id"`
	Method string `json:"method"`
	Params any    `json:"params,omitempty"`
}

// call sends {id, method, params} and waits for the response with the
// same id, returning its result field verbatim (nil if the response
// carried none). A CDP error response, a dead connection, or ctx
// expiring all return an error; a ctx-expired call removes its
// pending entry so the late response is dropped, not leaked.
func (c *cdpClient) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	if c == nil {
		return nil, errCDPClosed
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	id := c.nextID.Add(1)
	payload, err := json.Marshal(cdpRequest{ID: id, Method: method, Params: params})
	if err != nil {
		return nil, fmt.Errorf("cdp %s: encode params: %w", method, err)
	}

	ch := make(chan cdpResponse, 1)
	c.mu.Lock()
	if c.termErr != nil {
		err := c.termErr
		c.mu.Unlock()
		return nil, err
	}
	c.pending[id] = cdpPendingCall{method: method, ch: ch}
	c.mu.Unlock()

	if err := c.writeMessage(ctx, payload); err != nil {
		c.removePending(id)
		return nil, fmt.Errorf("cdp %s: write: %w", method, err)
	}

	select {
	case resp := <-ch:
		return resp.result, resp.err
	case <-ctx.Done():
		c.removePending(id)
		return nil, fmt.Errorf("cdp %s: %w", method, ctx.Err())
	}
}

func (c *cdpClient) removePending(id int64) {
	c.mu.Lock()
	delete(c.pending, id)
	c.mu.Unlock()
}

// writeMessage serializes websocket writes: CDP frames must not
// interleave, and the screencast ack is written from the read loop
// while calls write from caller goroutines. The mutex is held only
// for the write itself, never while waiting for a response, so the
// ack path cannot deadlock against a pending call.
func (c *cdpClient) writeMessage(ctx context.Context, payload []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return c.conn.Write(ctx, websocket.MessageText, payload)
}

// evaluate runs expression via Runtime.evaluate with returnByValue and
// awaitPromise, and returns its string value. JS exceptions and
// non-string results (undefined, numbers, objects...) are errors with
// the type/description Chrome reported, so callers can always treat a
// nil error as "got the string".
func (c *cdpClient) evaluate(ctx context.Context, expression string) (string, error) {
	raw, err := c.call(ctx, "Runtime.evaluate", map[string]any{
		"expression":    expression,
		"returnByValue": true,
		"awaitPromise":  true,
	})
	if err != nil {
		return "", err
	}
	var out struct {
		Result struct {
			Type        string          `json:"type"`
			Subtype     string          `json:"subtype"`
			Description string          `json:"description"`
			Value       json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text      string `json:"text"`
			Exception *struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("cdp evaluate: decode result: %w", err)
	}
	if out.ExceptionDetails != nil {
		detail := out.ExceptionDetails.Text
		if out.ExceptionDetails.Exception != nil && out.ExceptionDetails.Exception.Description != "" {
			// Description is "Error: message\n    at ..." — the
			// first line is the useful part for a status line/log.
			detail = firstLine(out.ExceptionDetails.Exception.Description)
		}
		if detail == "" {
			detail = "unknown exception"
		}
		return "", fmt.Errorf("cdp evaluate: %s", detail)
	}
	if out.Result.Type != "string" {
		detail := out.Result.Type
		if out.Result.Subtype != "" {
			detail += "/" + out.Result.Subtype
		}
		if out.Result.Description != "" {
			detail += ": " + firstLine(out.Result.Description)
		}
		return "", fmt.Errorf("cdp evaluate: expected string result, got %s", detail)
	}
	var value string
	if err := json.Unmarshal(out.Result.Value, &value); err != nil {
		return "", fmt.Errorf("cdp evaluate: decode string value: %w", err)
	}
	return value, nil
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return strings.TrimSpace(s)
}

// startScreencast enables the Page domain and starts a JPEG screencast
// capped at maxWidth x maxHeight. Each Page.screencastFrame event is
// base64-decoded and passed to onFrame, then acked with
// Page.screencastFrameAck — without the ack Chrome stops sending
// frames, so the ack is sent even if the frame fails to decode.
//
// onFrame runs on the client's read-loop goroutine and must not block
// for long: stalling it stalls response dispatch and the ack, which
// throttles the whole stream. The intended consumer just decodes and
// keeps the latest frame. The jpeg slice is freshly allocated per
// frame and ownership passes to onFrame; it is never reused.
//
// Calling startScreencast again replaces the handler and restarts the
// stream with the new bounds.
func (c *cdpClient) startScreencast(ctx context.Context, maxWidth, maxHeight int, onFrame func(jpeg []byte)) error {
	if c == nil {
		return errCDPClosed
	}
	if maxWidth <= 0 || maxHeight <= 0 {
		return fmt.Errorf("cdp screencast: invalid max size %dx%d", maxWidth, maxHeight)
	}
	if onFrame == nil {
		return errors.New("cdp screencast: nil frame handler")
	}
	// Install the handler before starting so a frame that arrives
	// ahead of the startScreencast response is not dropped.
	c.mu.Lock()
	c.onFrame = onFrame
	c.mu.Unlock()

	clearHandler := func() {
		c.mu.Lock()
		c.onFrame = nil
		c.mu.Unlock()
	}
	if _, err := c.call(ctx, "Page.enable", nil); err != nil {
		clearHandler()
		return err
	}
	if _, err := c.call(ctx, "Page.startScreencast", map[string]any{
		"format":        "jpeg",
		"quality":       80,
		"maxWidth":      maxWidth,
		"maxHeight":     maxHeight,
		"everyNthFrame": 2,
	}); err != nil {
		clearHandler()
		return err
	}
	return nil
}

// cdpEnvelope is one inbound message: a response (id set), an event
// (method set), or neither we care about.
type cdpEnvelope struct {
	ID     *int64          `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// readLoop is the only reader. It dispatches responses to pending
// calls by id and screencast frames to the handler; any read error
// (Chrome exit, close, protocol failure) terminates the client and
// fails everything pending.
func (c *cdpClient) readLoop() {
	for {
		_, data, err := c.conn.Read(context.Background())
		if err != nil {
			c.terminate(fmt.Errorf("cdp read: %w", err))
			return
		}
		var env cdpEnvelope
		if err := json.Unmarshal(data, &env); err != nil {
			continue // not a CDP message we can act on; keep the stream
		}
		switch {
		case env.ID != nil:
			c.dispatchResponse(*env.ID, env)
		case env.Method == "Page.screencastFrame":
			c.dispatchScreencastFrame(env.Params)
		default:
			// Other events (Page.loadEventFired, Runtime.*...) are
			// not consumed by the panel.
		}
	}
}

func (c *cdpClient) dispatchResponse(id int64, env cdpEnvelope) {
	c.mu.Lock()
	p, ok := c.pending[id]
	if ok {
		delete(c.pending, id)
	}
	c.mu.Unlock()
	if !ok {
		return // ack reply, or a call that already timed out
	}
	if env.Error != nil {
		p.ch <- cdpResponse{err: fmt.Errorf("cdp %s: %s (code %d)", p.method, env.Error.Message, env.Error.Code)}
		return
	}
	p.ch <- cdpResponse{result: env.Result}
}

// dispatchScreencastFrame decodes one frame, hands it to the handler,
// and acks it. The ack is what keeps Chrome sending, so it goes out
// even when the payload is undecodable or no handler is installed.
func (c *cdpClient) dispatchScreencastFrame(params json.RawMessage) {
	var frame struct {
		Data      string `json:"data"`
		SessionID int64  `json:"sessionId"`
	}
	if err := json.Unmarshal(params, &frame); err != nil {
		return // no sessionId to ack; nothing useful to do
	}
	if jpeg, err := base64.StdEncoding.DecodeString(frame.Data); err == nil {
		c.mu.Lock()
		onFrame := c.onFrame
		c.mu.Unlock()
		if onFrame != nil {
			// Direct call on the read loop by design (see
			// startScreencast): the consumer only keeps the
			// latest frame, and jpeg is a fresh allocation it
			// may retain.
			onFrame(jpeg)
		}
	}
	c.ackScreencastFrame(frame.SessionID)
}

// ackScreencastFrame sends Page.screencastFrameAck fire-and-forget:
// the reply carries an id nobody waits on and is dropped by dispatch.
// A failed ack write means the connection is dead, so close the
// client (from a fresh goroutine — this runs on the read loop) to
// fail pending calls promptly instead of hanging until Chrome notices.
func (c *cdpClient) ackScreencastFrame(sessionID int64) {
	id := c.nextID.Add(1)
	payload, err := json.Marshal(cdpRequest{
		ID:     id,
		Method: "Page.screencastFrameAck",
		Params: map[string]any{"sessionId": sessionID},
	})
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.writeMessage(ctx, payload); err != nil {
		go c.close()
	}
}

// decodeTikTokJPEG decodes one screencast JPEG frame.
func decodeTikTokJPEG(data []byte) (image.Image, error) {
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode tiktok jpeg: %w", err)
	}
	return img, nil
}

// maxTikTokFramePixels caps tiktokFrameToRGB output. The panel is a
// few dozen cells; anything near this is a caller bug, and returning
// nil beats attempting a huge allocation.
const maxTikTokFramePixels = 1 << 24

// tiktokFrameToRGB converts img to a width x height RGB24 frame
// (row-major, 3 bytes per pixel — the format renderTikTokFrame
// consumes), scaling to fill and center-cropping the overflow the way
// the ffmpeg path's scale+crop filter does. Every source pixel counts
// when shrinking: picking single pixels turns video into confetti.
// Returns nil for a nil/empty image or invalid dimensions.
func tiktokFrameToRGB(img image.Image, width, height int) []byte {
	if img == nil || width <= 0 || height <= 0 ||
		int64(width)*int64(height) > maxTikTokFramePixels {
		return nil
	}
	bounds := img.Bounds()
	srcW, srcH := bounds.Dx(), bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil
	}

	// Largest centered source rectangle with the target aspect ratio.
	cropW, cropH := srcW, srcH
	if int64(srcW)*int64(height) > int64(srcH)*int64(width) {
		cropW = max(1, srcH*width/height) // source too wide: crop columns
	} else {
		cropH = max(1, srcW*height/width) // source too tall: crop rows
	}
	origin := bounds.Min.Add(image.Pt((srcW-cropW)/2, (srcH-cropH)/2))
	crop := image.Rectangle{Min: origin, Max: origin.Add(image.Pt(cropW, cropH))}

	scaled := image.NewRGBA(image.Rect(0, 0, width, height))
	xdraw.BiLinear.Scale(scaled, scaled.Bounds(), img, crop, xdraw.Src, nil)
	frame := make([]byte, 0, width*height*3)
	for i := 0; i < len(scaled.Pix); i += 4 {
		frame = append(frame, scaled.Pix[i], scaled.Pix[i+1], scaled.Pix[i+2])
	}
	return frame
}

// tiktokRect is an area of the page as fractions of the viewport, so it
// maps onto a screencast frame of any size.
type tiktokRect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// onScreen clips the rect to the viewport. It is not ok while less than
// 60% is visible: the feed is mid-scroll between two videos.
func (r tiktokRect) onScreen() (tiktokRect, bool) {
	x0, y0 := max(r.X, 0), max(r.Y, 0)
	x1, y1 := min(r.X+r.W, 1), min(r.Y+r.H, 1)
	if x1 <= x0 || y1 <= y0 || (x1-x0)*(y1-y0) < 0.6*r.W*r.H {
		return tiktokRect{}, false
	}
	return tiktokRect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}, true
}

// cropTikTokPage cuts the video out of a page frame, leaving TikTok's
// sidebar behind. An empty rect keeps the whole page.
func cropTikTokPage(img image.Image, rect tiktokRect) image.Image {
	source, ok := img.(interface {
		SubImage(image.Rectangle) image.Image
	})
	if !ok || rect.W <= 0 || rect.H <= 0 {
		return img
	}
	b := img.Bounds()
	w, h := float64(b.Dx()), float64(b.Dy())
	cropped := source.SubImage(image.Rect(
		b.Min.X+int(rect.X*w), b.Min.Y+int(rect.Y*h),
		b.Min.X+int((rect.X+rect.W)*w), b.Min.Y+int((rect.Y+rect.H)*h)))
	if cropped.Bounds().Empty() {
		return img
	}
	return cropped
}
