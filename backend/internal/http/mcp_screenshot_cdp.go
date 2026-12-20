package httpapi

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"time"
)

type cdpShotOptions struct {
	Width           int
	Height          int
	FullPage        bool
	ScrollY         int
	DismissOverlays bool
}

var reDevToolsWS = regexp.MustCompile(`DevTools listening on (ws://[^\s]+)`)

const cdpDismissOverlaysJS = `(() => {
  const clickMatch = /^(accetta|accept|accept all|accetta tutti|rifiuta|reject|chiudi|close|ok|got it)$/i;
  const selectors = ['#onetrust-accept-btn-handler', '.iubenda-cs-accept-btn', '[class*="cookie"] button', '[class*="consent"] button', '[id*="cookie"] button'];
  for (const sel of selectors) {
    for (const btn of document.querySelectorAll(sel)) {
      const txt = (btn.innerText || btn.getAttribute('aria-label') || '').trim();
      if (txt && clickMatch.test(txt)) {
        try { btn.click(); } catch {}
      }
    }
  }
  const hideSelectors = ['.preloader', '#preloader', '[class*="preloader"]', '[class*="splash"]', '[id*="iubenda"]', '#onetrust-consent-sdk', '[class*="cookie-banner"]', '[class*="cookie-consent"]'];
  for (const sel of hideSelectors) {
    for (const el of document.querySelectorAll(sel)) {
      el.style.setProperty('display', 'none', 'important');
      el.style.setProperty('opacity', '0', 'important');
      el.style.setProperty('visibility', 'hidden', 'important');
      el.style.setProperty('pointer-events', 'none', 'important');
    }
  }
  const vw = window.innerWidth || 1440;
  const vh = window.innerHeight || 900;
  for (const el of document.querySelectorAll('div, section, aside')) {
    const tag = el.tagName.toLowerCase();
    if (tag === 'main' || el.querySelector('video, main, h1')) continue;
    const cs = getComputedStyle(el);
    if ((cs.position === 'fixed' || cs.position === 'absolute') && (Number(cs.zIndex) || 0) >= 40) {
      const r = el.getBoundingClientRect();
      if (r.width >= vw * 0.7 && r.height >= vh * 0.7) {
        el.style.setProperty('display', 'none', 'important');
        el.style.setProperty('pointer-events', 'none', 'important');
      }
    }
  }
  document.documentElement.classList.remove('is-loading');
  document.body.classList.remove('is-loading');
  document.documentElement.style.overflow = 'auto';
  document.body.style.overflow = 'auto';
  for (const hdr of document.querySelectorAll('header')) hdr.classList.remove('is-loading');
})()`

const cdpScrollStepJS = `((y) => { window.scrollTo(0, y); return document.documentElement.scrollHeight; })`

const cdpExpandPreviewIframeJS = `(async (vh) => {
  const frame = document.querySelector('iframe');
  if (!frame || !frame.contentDocument || !frame.contentWindow) {
    for (const img of document.querySelectorAll('img')) img.loading = 'eager';
    await Promise.all(Array.from(document.querySelectorAll('img')).map((img) => {
      if (img.complete) return Promise.resolve();
      return new Promise((res) => {
        const t = setTimeout(res, 2000);
        img.addEventListener('load', () => { clearTimeout(t); res(); }, { once: true });
        img.addEventListener('error', () => { clearTimeout(t); res(); }, { once: true });
      });
    }));
    return 0;
  }
  const fdoc = frame.contentDocument;
  const fwin = frame.contentWindow;
  for (const el of fdoc.querySelectorAll('*')) {
    const cls = typeof el.className === 'string' ? el.className : '';
    if (!cls) continue;
    if (/(?:^|\s|[:!])(?:min-)?h-(?:screen|\[\d+s?vh\])(?=\s|$)/.test(cls)) {
      const rect = el.getBoundingClientRect();
      const locked = Math.round(Math.min(Math.max(rect.height, vh * 0.5), vh * 1.2));
      if (/\bmin-h-/.test(cls)) el.style.setProperty('min-height', locked + 'px', 'important');
      if (/(?:^|\s|[:!])h-(?:screen|\[\d+s?vh\])(?=\s|$)/.test(cls)) el.style.setProperty('height', locked + 'px', 'important');
    }
  }
  for (const v of fdoc.querySelectorAll('video')) {
    const poster = v.getAttribute('poster');
    if (poster && (v.readyState < 2 || v.videoWidth === 0)) {
      v.style.backgroundImage = 'url("' + poster + '")';
      v.style.backgroundSize = 'cover';
      v.style.backgroundPosition = 'center';
      try { v.pause(); } catch {}
    }
  }
  for (const img of fdoc.querySelectorAll('img')) img.loading = 'eager';
  let innerH = Math.max(fdoc.documentElement.scrollHeight, fdoc.body ? fdoc.body.scrollHeight : 0);
  const targetH = Math.min(Math.max(innerH, vh), 16000);
  if (innerH > vh) {
    frame.style.height = targetH + 'px';
    frame.style.minHeight = targetH + 'px';
    let p = frame.parentElement;
    while (p && p !== document.documentElement) {
      p.style.height = 'auto';
      p.style.minHeight = targetH + 'px';
      p.style.maxHeight = 'none';
      p.style.overflow = 'visible';
      p = p.parentElement;
    }
    document.documentElement.style.height = 'auto';
    document.documentElement.style.overflow = 'visible';
    if (document.body) {
      document.body.style.height = 'auto';
      document.body.style.overflow = 'visible';
    }
  }
  for (let step = 1; step <= 16; step++) {
    const y = step * vh;
    if (y > targetH && step > 1) break;
    fwin.scrollTo(0, y);
    window.scrollTo(0, y);
    await new Promise((r) => setTimeout(r, 90));
  }
  fwin.scrollTo(0, 0);
  window.scrollTo(0, 0);
  await new Promise((r) => setTimeout(r, 200));
  await Promise.all(Array.from(fdoc.querySelectorAll('img')).map((img) => {
    if (img.complete && img.naturalWidth > 0) return Promise.resolve();
    return new Promise((res) => {
      const t = setTimeout(res, 3000);
      img.addEventListener('load', () => { clearTimeout(t); res(); }, { once: true });
      img.addEventListener('error', () => { clearTimeout(t); res(); }, { once: true });
    });
  }));
  await new Promise((r) => setTimeout(r, 150));
  return Math.min(Math.max(fdoc.documentElement.scrollHeight, fdoc.body ? fdoc.body.scrollHeight : 0, targetH), 16000);
})`

func runCDPScreenshot(ctx context.Context, browserBin, targetURL string, opts cdpShotOptions) ([]byte, error) {
	userDataDir, err := os.MkdirTemp("", "mawam-cdp-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(userDataDir) }()

	runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(runCtx, browserBin,
		"--headless=new",
		"--remote-debugging-port=0",
		"--user-data-dir="+userDataDir,
		"--use-gl=angle",
		"--use-angle=swiftshader",
		"--enable-unsafe-swiftshader",
		"--no-sandbox",
		"--disable-dev-shm-usage",
		"--hide-scrollbars",
		fmt.Sprintf("--window-size=%d,%d", opts.Width, opts.Height),
		"about:blank",
	)
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}()

	wsRoot, err := waitForDevToolsWS(runCtx, stderrPipe)
	if err != nil {
		return nil, err
	}
	pageWSURL, err := resolveCDPPageTarget(runCtx, wsRoot)
	if err != nil {
		return nil, err
	}

	cdp, err := dialCDPWebSocket(runCtx, pageWSURL)
	if err != nil {
		return nil, err
	}
	defer func() { _ = cdp.close() }()

	if _, err := cdp.call(runCtx, "Page.enable", nil); err != nil {
		return nil, err
	}
	if _, err := cdp.call(runCtx, "Runtime.enable", nil); err != nil {
		return nil, err
	}
	_, err = cdp.call(runCtx, "Emulation.setDeviceMetricsOverride", map[string]any{
		"width":             opts.Width,
		"height":            opts.Height,
		"deviceScaleFactor": 1,
		"mobile":            opts.Width <= 430,
	})
	if err != nil {
		return nil, err
	}

	if _, err := cdp.call(runCtx, "Page.navigate", map[string]any{"url": targetURL}); err != nil {
		return nil, err
	}
	_ = cdp.waitForEvent(runCtx, "Page.loadEventFired", 15*time.Second)
	sleepCtx(runCtx, 800*time.Millisecond)
	_, _ = cdp.eval(runCtx, "document.fonts && document.fonts.ready ? document.fonts.ready.then(() => true) : true", true)

	if opts.DismissOverlays {
		_, _ = cdp.eval(runCtx, cdpDismissOverlaysJS, false)
		sleepCtx(runCtx, 450*time.Millisecond)
	}

	captureParams := map[string]any{
		"format":      "png",
		"fromSurface": true,
	}
	if opts.FullPage {
		scrollH := opts.Height
		for step := 1; step <= 10; step++ {
			y := step * opts.Height
			if y > scrollH && step > 1 {
				break
			}
			val, err := cdp.eval(runCtx, fmt.Sprintf("%s(%d)", cdpScrollStepJS, y), false)
			if err == nil {
				if h, ok := val.(float64); ok && int(h) > scrollH {
					scrollH = int(h)
				}
			}
			sleepCtx(runCtx, 120*time.Millisecond)
		}
		_, _ = cdp.eval(runCtx, fmt.Sprintf("window.scrollTo(0, %d); document.documentElement.scrollHeight", opts.ScrollY), false)
		sleepCtx(runCtx, 300*time.Millisecond)
		if val, err := cdp.eval(runCtx, fmt.Sprintf("%s(%d)", cdpExpandPreviewIframeJS, opts.Height), true); err == nil {
			if h, ok := val.(float64); ok && int(h) > scrollH {
				scrollH = int(h)
			}
		}
		sleepCtx(runCtx, 250*time.Millisecond)
		if val, err := cdp.eval(runCtx, "Math.max(document.documentElement.scrollHeight, document.body ? document.body.scrollHeight : 0)", false); err == nil {
			if h, ok := val.(float64); ok && int(h) > scrollH {
				scrollH = int(h)
			}
		}
		captureH := scrollH
		if captureH < opts.Height {
			captureH = opts.Height
		}
		if captureH > 16000 {
			captureH = 16000
		}
		captureParams["captureBeyondViewport"] = true
		captureParams["clip"] = map[string]any{
			"x":      0,
			"y":      opts.ScrollY,
			"width":  opts.Width,
			"height": captureH,
			"scale":  1,
		}
	} else if opts.ScrollY > 0 {
		_, _ = cdp.eval(runCtx, fmt.Sprintf("window.scrollTo(0, %d)", opts.ScrollY), false)
		sleepCtx(runCtx, 250*time.Millisecond)
	}

	res, err := cdp.call(runCtx, "Page.captureScreenshot", captureParams)
	if err != nil {
		return nil, err
	}
	b64, _ := res["data"].(string)
	if b64 == "" {
		return nil, errors.New("CDP Page.captureScreenshot returned empty data")
	}
	return base64.StdEncoding.DecodeString(b64)
}

func waitForDevToolsWS(ctx context.Context, r io.Reader) (string, error) {
	ch := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(r)
		for sc.Scan() {
			if m := reDevToolsWS.FindStringSubmatch(sc.Text()); len(m) > 1 {
				ch <- m[1]
				return
			}
		}
		close(ch)
	}()
	select {
	case ws, ok := <-ch:
		if !ok || ws == "" {
			return "", errors.New("chrome exited before reporting DevTools WebSocket URL")
		}
		return ws, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func resolveCDPPageTarget(ctx context.Context, browserWS string) (string, error) {
	u, err := url.Parse(browserWS)
	if err != nil {
		return "", err
	}
	listURL := fmt.Sprintf("http://%s/json/list", u.Host)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, listURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	var targets []struct {
		Type                 string `json:"type"`
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&targets); err != nil {
		return "", err
	}
	for _, t := range targets {
		if t.Type == "page" && t.WebSocketDebuggerURL != "" {
			return t.WebSocketDebuggerURL, nil
		}
	}
	return "", errors.New("no page target found in DevTools /json/list")
}

type cdpClient struct {
	conn net.Conn
	br   *bufio.Reader
	seq  int
}

func dialCDPWebSocket(ctx context.Context, rawURL string) (*cdpClient, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", u.Host)
	if err != nil {
		return nil, err
	}
	keyBytes := make([]byte, 16)
	_, _ = rand.Read(keyBytes)
	wsKey := base64.StdEncoding.EncodeToString(keyBytes)
	reqStr := fmt.Sprintf("GET %s HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n\r\n",
		u.RequestURI(), u.Host, wsKey)
	if _, err := conn.Write([]byte(reqStr)); err != nil {
		_ = conn.Close()
		return nil, err
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		_ = conn.Close()
		return nil, fmt.Errorf("websocket upgrade failed: %s", resp.Status)
	}
	h := sha1.Sum([]byte(wsKey + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	expected := base64.StdEncoding.EncodeToString(h[:])
	if resp.Header.Get("Sec-WebSocket-Accept") != expected {
		_ = conn.Close()
		return nil, errors.New("websocket accept mismatch")
	}
	return &cdpClient{conn: conn, br: br}, nil
}

func (c *cdpClient) close() error {
	return c.conn.Close()
}

func (c *cdpClient) eval(ctx context.Context, expr string, awaitPromise bool) (any, error) {
	res, err := c.call(ctx, "Runtime.evaluate", map[string]any{
		"expression":    expr,
		"returnByValue": true,
		"awaitPromise":  awaitPromise,
	})
	if err != nil {
		return nil, err
	}
	r, _ := res["result"].(map[string]any)
	return r["value"], nil
}

func (c *cdpClient) call(ctx context.Context, method string, params map[string]any) (map[string]any, error) {
	c.seq++
	id := c.seq
	payload, err := json.Marshal(map[string]any{"id": id, "method": method, "params": params})
	if err != nil {
		return nil, err
	}
	if err := c.writeTextFrame(payload); err != nil {
		return nil, err
	}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		msg, err := c.readTextMessage(ctx)
		if err != nil {
			return nil, err
		}
		var env struct {
			ID     int            `json:"id"`
			Result map[string]any `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(msg, &env) != nil || env.ID != id {
			continue
		}
		if env.Error != nil {
			return nil, errors.New(env.Error.Message)
		}
		return env.Result, nil
	}
}

func (c *cdpClient) waitForEvent(ctx context.Context, method string, maxWait time.Duration) error {
	waitCtx, cancel := context.WithTimeout(ctx, maxWait)
	defer cancel()
	for {
		msg, err := c.readTextMessage(waitCtx)
		if err != nil {
			return err
		}
		var env struct {
			Method string `json:"method"`
		}
		if json.Unmarshal(msg, &env) == nil && env.Method == method {
			return nil
		}
	}
}

func (c *cdpClient) writeTextFrame(payload []byte) error {
	var buf bytes.Buffer
	buf.WriteByte(0x81) // FIN + text
	n := len(payload)
	switch {
	case n <= 125:
		buf.WriteByte(0x80 | byte(n))
	case n <= 65535:
		buf.WriteByte(0x80 | 126)
		_ = binary.Write(&buf, binary.BigEndian, uint16(n))
	default:
		buf.WriteByte(0x80 | 127)
		_ = binary.Write(&buf, binary.BigEndian, uint64(n))
	}
	var mask [4]byte
	_, _ = rand.Read(mask[:])
	buf.Write(mask[:])
	masked := make([]byte, n)
	for i, b := range payload {
		masked[i] = b ^ mask[i%4]
	}
	buf.Write(masked)
	_, err := c.conn.Write(buf.Bytes())
	return err
}

func (c *cdpClient) readTextMessage(ctx context.Context) ([]byte, error) {
	if deadline, ok := ctx.Deadline(); ok {
		_ = c.conn.SetReadDeadline(deadline)
	}
	var full bytes.Buffer
	for {
		hdr := make([]byte, 2)
		if _, err := io.ReadFull(c.br, hdr); err != nil {
			return nil, err
		}
		fin := (hdr[0] & 0x80) != 0
		opcode := hdr[0] & 0x0f
		masked := (hdr[1] & 0x80) != 0
		length := uint64(hdr[1] & 0x7f)
		if length == 126 {
			var ext uint16
			if err := binary.Read(c.br, binary.BigEndian, &ext); err != nil {
				return nil, err
			}
			length = uint64(ext)
		} else if length == 127 {
			if err := binary.Read(c.br, binary.BigEndian, &length); err != nil {
				return nil, err
			}
		}
		var mask [4]byte
		if masked {
			if _, err := io.ReadFull(c.br, mask[:]); err != nil {
				return nil, err
			}
		}
		payload := make([]byte, length)
		if _, err := io.ReadFull(c.br, payload); err != nil {
			return nil, err
		}
		if masked {
			for i := range payload {
				payload[i] ^= mask[i%4]
			}
		}
		switch opcode {
		case 0x8:
			return nil, io.EOF
		case 0x9: // ping -> pong
			continue
		case 0xA: // pong
			continue
		default:
			full.Write(payload)
			if fin {
				return full.Bytes(), nil
			}
		}
	}
}

func sleepCtx(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
}
