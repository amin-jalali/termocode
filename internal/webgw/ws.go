//go:build unix

package webgw

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/amin-jalali/termocode/internal/crash"
	"github.com/amin-jalali/termocode/internal/webdevices"
	"github.com/amin-jalali/termocode/internal/webproto"
)

// The WebSocket end of the gateway (WEB-8). One browser tab is one
// WebSocket and one connection to the hub in the UI process. The gateway
// is a pipe with limits: it checks every browser message against the
// protocol and the op table before the hub sees it, and it never makes up
// a message of its own except an error for a refused request.
//
// Order on a new connection:
//   - before the upgrade: an exact Origin, the termocode.v2 subprotocol, a
//     live session to log in to, a gateway that is not stopping (each
//     refusal is a rate-limited reject line in the audit log; the page
//     asks POST /ws/check why, since the browser hides the status);
//   - after it: no HTTP deadlines (the WebSocket has its own), no
//     compression (never-do 11), a 4 KiB read limit until hello;
//   - hello within HelloWait, v 2 (else 4011), a live token (else 4001 or
//     4002);
//   - then the hub: the "open" line, the hello without its token, and from
//     there one line per message both ways.

// Subprotocol is the one WebSocket subprotocol the gateway speaks.
const Subprotocol = "termocode.v2"

// WSConfig sets up the WebSocket endpoint.
type WSConfig struct {
	// Site is the one origin the browser may connect from.
	Site Site
	// Tokens are the live sessions; hello carries one.
	Tokens *Tokens
	// Audit hears connects, disconnects and refused messages (nil: none).
	Audit *Audit
	// Dial opens a new connection to the hub (<key>.web.sock).
	Dial func(ctx context.Context) (net.Conn, error)
	// Now is the clock (nil: time.Now).
	Now func() time.Time
	// Activity hears every act of the user (a request, a ping from a
	// visible page): the gateway's idle timer. nil: nobody listens.
	Activity func()

	// HelloWait is how long a new connection may take to say hello.
	HelloWait time.Duration
	// WriteWait bounds one write to the browser; a browser that does not
	// read for this long is too slow (4008).
	WriteWait time.Duration
	// HubWait bounds one write to the hub.
	HubWait time.Duration
	// PingEvery is how often the gateway pings the browser; a pong must
	// come within PongWait or the link is dead.
	PingEvery, PongWait time.Duration
	// MaxViewers caps the browsers connected at once (web_max_viewers).
	MaxViewers int
	// ThrottleMax: held back by the rate limits this long in one go, a
	// connection is closed with 1008.
	ThrottleMax time.Duration
	// Devices are the paired devices (nil: none). A paired device's
	// hello is refused with 4003 once it is no longer in the store.
	Devices *webdevices.Store
	// Control answers control.challenge / control.ask (nil: not here).
	Control *Control
	// WatchTokens gives a paired device a watch token (app.watch_token,
	// MOB-23); nil: the op is not available.
	WatchTokens *WatchTokens
	// PhoneWatch (web_phone "on", MOB-31): each ping a paired, non-guest
	// device's link answers is use (its session and Activity), so a phone
	// that only watches keeps the gateway up. Max still ends the session.
	PhoneWatch bool
	// Push keeps the phones' UnifiedPush endpoints (push.subscribe,
	// MOB-32; nil: not here).
	Push *UnifiedPush

	// Home is the key of this gateway's own workspace (MOB-50): a frame
	// with no ws or this ws goes to Dial's hub. "" for none.
	Home string
	// DialWS opens a connection to the hub of another running workspace
	// of the same user, by key (nil: this gateway is not a door; frames
	// for other workspaces are refused).
	DialWS func(ctx context.Context, ws string) (net.Conn, error)
	// MaxHubs caps the other workspaces one browser has open at once
	// (web_projects_max; 0: webproto.MaxHubs).
	MaxHubs int
	// Voice lets a device use the laptop's "hi termo" engine over binary
	// frames (voice_stream.go); nil: a binary frame closes the link.
	Voice *VoiceStreams
}

// Defaults of WSConfig.
const (
	DefaultHelloWait = 5 * time.Second
	DefaultWriteWait = 5 * time.Second
	DefaultHubWait   = 15 * time.Second
	DefaultPingEvery = 25 * time.Second
	DefaultPongWait  = 10 * time.Second
)

// closeInternal (1011) is for a fault inside the gateway. It is not in
// the protocol's table: the page shows its generic error for it, as for
// a link that just broke.
const closeInternal = webproto.CloseCode(websocket.StatusInternalError)

// maxHubLine caps one line from the hub. The hub's whole queue to one
// browser is 2 MiB, so no real line comes near it.
const maxHubLine = 4 << 20

// WS serves GET /ws.
type WS struct {
	cfg WSConfig

	mu      sync.Mutex
	conns   map[*wsConn]struct{} // past hello
	stopped bool
	wg      sync.WaitGroup

	rejectLog  *Bucket // audit lines for refused attempts and checks
	checkLimit *Bucket // POST /ws/check requests
}

// NewWS makes the endpoint; zero durations get their defaults.
func NewWS(cfg WSConfig) *WS {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.HelloWait <= 0 {
		cfg.HelloWait = DefaultHelloWait
	}
	if cfg.WriteWait <= 0 {
		cfg.WriteWait = DefaultWriteWait
	}
	if cfg.HubWait <= 0 {
		cfg.HubWait = DefaultHubWait
	}
	if cfg.PingEvery <= 0 {
		cfg.PingEvery = DefaultPingEvery
	}
	if cfg.PongWait <= 0 {
		cfg.PongWait = DefaultPongWait
	}
	if cfg.MaxViewers <= 0 {
		cfg.MaxViewers = DefaultMaxViewers
	}
	if cfg.ThrottleMax <= 0 {
		cfg.ThrottleMax = DefaultThrottleMax
	}
	if cfg.MaxHubs <= 0 {
		cfg.MaxHubs = webproto.MaxHubs
	}
	return &WS{cfg: cfg, conns: map[*wsConn]struct{}{},
		rejectLog:  NewBucket(blockedAuditPerSecond, blockedAuditBurst),
		checkLimit: NewBucket(AuthRatePerSecond, AuthRatePerSecond)}
}

// Count is the number of browsers connected now (past hello).
func (s *WS) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.conns)
}

// CloseAll closes every browser with code and refuses new ones from now
// on. It waits at most wait for the closes to finish.
func (s *WS) CloseAll(code webproto.CloseCode, wait time.Duration) {
	s.mu.Lock()
	s.stopped = true
	conns := make([]*wsConn, 0, len(s.conns))
	for c := range s.conns {
		conns = append(conns, c)
	}
	s.mu.Unlock()
	var wg sync.WaitGroup
	for _, c := range conns {
		wg.Add(1)
		crash.Go("web gateway: closing a link", func() {
			defer wg.Done()
			c.close(code)
		})
	}
	done := make(chan struct{})
	crash.Go("web gateway: waiting for the links", func() {
		wg.Wait()
		close(done)
	})
	select {
	case <-done:
	case <-time.After(wait):
	}
}

// Wait waits until every connection handler returned. Call it after
// CloseAll.
func (s *WS) Wait() { s.wg.Wait() }

func (s *WS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == CheckPath {
		s.serveCheck(w, r)
		return
	}
	if !s.upgradeOK(w, r) {
		return
	}
	defer s.wg.Done()
	// The server's request deadlines would cut the WebSocket off after
	// ReadTimeout; the WebSocket has its own (hello, writes, pings).
	rc := http.NewResponseController(w)
	if rc.SetReadDeadline(time.Time{}) != nil || rc.SetWriteDeadline(time.Time{}) != nil {
		refuse(w, http.StatusInternalServerError, "cannot serve a WebSocket here")
		return
	}
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		Subprotocols:    []string{Subprotocol},
		CompressionMode: websocket.CompressionDisabled,
	})
	if err != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	c := &wsConn{s: s, ws: ws, ctx: ctx, cancel: cancel, closed: make(chan struct{}), gate: newGate()}
	c.serve()
}

// upgradeOK refuses, before the upgrade, what can never become a
// session. The guard checked Host and Origin already; the Origin check is
// repeated here so this handler is safe on its own.
func (s *WS) upgradeOK(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodGet || !headerHasToken(r.Header, "Upgrade", "websocket") {
		s.reject(w, http.StatusBadRequest, "not_websocket", "need a WebSocket")
		return false
	}
	origins := r.Header.Values("Origin")
	if !s.cfg.Site.hasHost(r.Host) || len(origins) != 1 || origins[0] != s.cfg.Site.Scheme+"://"+r.Host {
		s.reject(w, http.StatusForbidden, "bad_origin", "wrong origin")
		return false
	}
	if !headerHasToken(r.Header, "Sec-WebSocket-Protocol", Subprotocol) {
		s.reject(w, http.StatusBadRequest, "subprotocol", "need the "+Subprotocol+" subprotocol")
		return false
	}
	if s.cfg.Tokens == nil || s.cfg.Tokens.Len() == 0 {
		// After a kill switch and a new start a page still holds its old
		// token: it learns why on /ws/check (the browser hides this status).
		s.reject(w, http.StatusUnauthorized, "signed_out", "no web session")
		return false
	}
	// Counted under the lock, so Wait after CloseAll misses no handler.
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		s.reject(w, http.StatusServiceUnavailable, "stopping", "the web panel is stopping")
		return false
	}
	s.wg.Add(1)
	return true
}

// reject refuses a /ws attempt before the upgrade and logs it as reject
// with the rule's name, while the rate allows: a page that retries
// without end cannot flood the log. The line has no value from the
// request.
func (s *WS) reject(w http.ResponseWriter, code int, why, msg string) {
	if s.rejectLog.Allow(s.cfg.Now()) {
		_ = s.cfg.Audit.Log(Event{Kind: EvReject, Code: code, Why: why})
	}
	refuse(w, code, msg)
}

// CheckPath is where the page asks whether its sign-in is still good.
const CheckPath = "/ws/check"

// serveCheck answers POST /ws/check {"token":"…"}. A browser hides the
// status of a WebSocket refused before the upgrade (it says 1006, as for
// a dropped network), so the page asks here when its socket never
// opened: 200 {"ok":true} for a live sign-in (the page retries), 401
// {"error":why} for one that is over (signed_out, expired, revoked: the
// page shows its sign-in). The check does not mark the session used.
func (s *WS) serveCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSON(w, http.StatusMethodNotAllowed, errorReply("method_not_allowed"))
		return
	}
	now := s.cfg.Now()
	if !s.checkLimit.Allow(now) {
		w.Header().Set("Retry-After", "1")
		if s.rejectLog.Allow(now) {
			_ = s.cfg.Audit.Log(Event{Kind: EvRateLimited, Code: http.StatusTooManyRequests, Op: "ws_check"})
		}
		writeJSON(w, http.StatusTooManyRequests, errorReply("rate_limited"))
		return
	}
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		writeJSON(w, http.StatusUnsupportedMediaType, errorReply("need_json"))
		return
	}
	tok, ok := decodeCheck(r.Body)
	if !ok {
		writeJSON(w, http.StatusBadRequest, errorReply("bad_request"))
		return
	}
	if why := s.signInOver(tok, now); why != "" {
		writeJSON(w, http.StatusUnauthorized, errorReply(why))
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// signInOver names why tok can no longer connect, or "" when it can.
func (s *WS) signInOver(tok string, now time.Time) string {
	if s.cfg.Tokens == nil {
		return "signed_out"
	}
	sess, err := s.cfg.Tokens.Peek(tok, now)
	switch {
	case errors.Is(err, ErrTokenExpired):
		return "expired"
	case err != nil:
		return "signed_out"
	case !s.deviceOK(sess.Device):
		return "revoked"
	}
	return ""
}

// decodeCheck reads exactly one JSON object with a string "token".
func decodeCheck(body io.Reader) (string, bool) {
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()
	var req struct {
		Token *string `json:"token"`
	}
	if err := dec.Decode(&req); err != nil || req.Token == nil {
		return "", false
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return "", false
	}
	return *req.Token, true
}

// headerHasToken reports whether a comma-separated header lists tok
// (case-insensitive, as HTTP tokens are).
func headerHasToken(h http.Header, key, tok string) bool {
	for _, v := range h.Values(key) {
		for _, part := range splitComma(v) {
			if equalFoldASCII(part, tok) {
				return true
			}
		}
	}
	return false
}

func splitComma(v string) []string {
	var out []string
	start := 0
	for i := 0; i <= len(v); i++ {
		if i == len(v) || v[i] == ',' {
			p := v[start:i]
			for len(p) > 0 && (p[0] == ' ' || p[0] == '\t') {
				p = p[1:]
			}
			for len(p) > 0 && (p[len(p)-1] == ' ' || p[len(p)-1] == '\t') {
				p = p[:len(p)-1]
			}
			out = append(out, p)
			start = i + 1
		}
	}
	return out
}

func equalFoldASCII(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		x, y := a[i], b[i]
		if 'A' <= x && x <= 'Z' {
			x += 'a' - 'A'
		}
		if 'A' <= y && y <= 'Z' {
			y += 'a' - 'A'
		}
		if x != y {
			return false
		}
	}
	return true
}

// wsConn is one browser connection.
type wsConn struct {
	s      *WS
	ws     *websocket.Conn
	ctx    context.Context // ends when the connection closes
	cancel context.CancelFunc

	id    string
	sess  Sess
	token string // to re-check the session's idle and max time; never logged

	hubSetMu sync.Mutex // guards hub and ended between hello and close
	hub      net.Conn
	ended    bool
	hubMu    sync.Mutex // one writer to the hub at a time
	hubW     *bufio.Writer

	once   sync.Once
	closed chan struct{}
	code   webproto.CloseCode // why it ended (set once, in close)

	hubErr bool // hub reader only: the hub sent an error for the connection

	lastID uint64 // browser reader only: the last request id
	gate   *gate

	grantLogin string      // browser reader only: the open control challenge
	asking     atomic.Bool // the laptop is being asked for control

	watcher   bool                // set at hello: an answered ping is use (PhoneWatch)
	name      string              // the device name from hello, for project hubs
	sideHello []byte              // hello without token or resume, for project hubs
	sideMu    sync.Mutex          // guards sides
	sides     map[string]*sideHub // MOB-50: the other workspaces' hubs, by key

	voice *VoiceSession // "hi termo" from this device (voice_stream.go); reader only
}

// serve runs one connection until it ends.
func (c *wsConn) serve() {
	defer c.close(webproto.CloseNormal) // no-op when something closed it first
	if !c.hello() {
		return
	}
	// A panic in either ends this link (the page reconnects); the
	// gateway keeps serving the others.
	crash.GoWith("web gateway: hub to page", c.fromHub, func() { c.close(webproto.CloseHubGone) })
	crash.GoWith("web gateway: keepalive", c.keepalive, func() { c.close(webproto.CloseHubGone) })
	c.fromBrowser()
}

// keepalive pings the browser; a link with no pong in time is dropped
// (1006: the page reconnects by itself).
func (c *wsConn) keepalive() {
	t := time.NewTicker(c.s.cfg.PingEvery)
	defer t.Stop()
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-t.C:
		}
		pctx, cancel := context.WithTimeout(c.ctx, c.s.cfg.PongWait)
		err := c.ws.Ping(pctx)
		cancel()
		if err != nil {
			c.end(webproto.CloseCode(websocket.StatusAbnormalClosure), false)
			return
		}
		if c.watcher {
			c.activity() // MOB-31: a phone that watches is use
		}
	}
}

// hello reads and checks the first message, then opens the hub
// connection. false: the connection was closed.
func (c *wsConn) hello() bool {
	c.ws.SetReadLimit(webproto.MaxHello)
	// A timer, not a read deadline: a cancelled read drops the link
	// without the close frame the page needs.
	late := time.AfterFunc(c.s.cfg.HelloWait, func() { c.protoError("hello_late", webproto.ClosePolicy) })
	typ, b, err := c.ws.Read(c.ctx)
	if !late.Stop() {
		return false
	}
	if err != nil {
		c.close(readEndCode(err))
		return false
	}
	if typ != websocket.MessageText {
		c.protoError("binary", webproto.CloseUnsupportedData)
		return false
	}
	msg, err := webproto.DecodeClient(b)
	if err != nil {
		if helloVersion(b) != webproto.Version {
			c.protoError("version", webproto.CloseUnsupportedVersion)
			return false
		}
		c.protoError("bad_hello", webproto.ClosePolicy)
		return false
	}
	h, ok := msg.(*webproto.Hello)
	if !ok {
		c.protoError("not_hello", webproto.ClosePolicy)
		return false
	}
	if h.V != webproto.Version {
		c.protoError("version", webproto.CloseUnsupportedVersion)
		return false
	}
	sess, err := c.s.cfg.Tokens.Check(h.Token, c.s.cfg.Now())
	if err != nil {
		code := webproto.CloseAuthFailed
		if errors.Is(err, ErrTokenExpired) {
			code = webproto.CloseTokenExpired
		}
		_ = c.s.cfg.Audit.Log(Event{Kind: EvAuthFail, Code: int(code), Why: "token"})
		c.close(code)
		return false
	}
	if !c.s.deviceOK(sess.Device) {
		_ = c.s.cfg.Audit.Log(Event{Kind: EvAuthFail, Code: int(webproto.CloseDeviceRevoked), Device: sess.Device, Why: "revoked"})
		c.s.cfg.Tokens.RevokeDevice(sess.Device)
		c.close(webproto.CloseDeviceRevoked)
		return false
	}
	c.sess, c.token = sess, h.Token
	c.watcher = c.s.watcher(sess.Device)
	if c.id, err = connID(); err != nil {
		c.close(closeInternal)
		return false
	}
	if code, ok := c.s.add(c); !ok {
		c.close(code)
		return false
	}
	// Fail closed: a connection the audit log cannot record is not let in.
	if err := c.s.cfg.Audit.Log(Event{Kind: EvConnect, Conn: c.id, Device: c.sess.Device}); err != nil {
		c.close(closeInternal)
		return false
	}
	if !c.openHub(h) {
		return false
	}
	c.ws.SetReadLimit(webproto.MaxFrame)
	c.activity()
	return true
}

// deviceOK: a session of a paired device ("dev-…") needs that device in
// the store, not marked for re-pairing. A launch-link session ("loc-…")
// has no device record.
func (s *WS) deviceOK(device string) bool {
	if !strings.HasPrefix(device, "dev-") {
		return true
	}
	if s.cfg.Devices == nil {
		return false
	}
	d, ok, err := s.cfg.Devices.Get(device)
	return err == nil && ok && !d.NeedsRepair
}

// watcher: with PhoneWatch, a session of the owner's own paired device
// (in the store, not a guest) watches. The launch link ("loc-…") and
// guests never keep the gateway up by being open.
func (s *WS) watcher(device string) bool {
	if !s.cfg.PhoneWatch || !strings.HasPrefix(device, "dev-") || s.cfg.Devices == nil {
		return false
	}
	d, ok, err := s.cfg.Devices.Get(device)
	return err == nil && ok && !d.Guest && !d.NeedsRepair
}

// CloseDevice closes every live connection of device with code and
// says how many.
func (s *WS) CloseDevice(device string, code webproto.CloseCode) int {
	s.mu.Lock()
	var conns []*wsConn
	for c := range s.conns {
		if c.sess.Device == device {
			conns = append(conns, c)
		}
	}
	s.mu.Unlock()
	for _, c := range conns {
		crash.Go("web gateway: closing a device", func() { c.close(code) })
	}
	return len(conns)
}

// helloVersion reads "v" of a hello the strict decoder refused (a newer
// page may carry fields this binary does not know); 0 if it is not one.
func helloVersion(b []byte) int {
	var head struct {
		T string `json:"t"`
		V int    `json:"v"`
	}
	if json.Unmarshal(b, &head) != nil || head.T != webproto.KindHello || head.V == 0 {
		return webproto.Version
	}
	return head.V
}

// openHub dials the hub and sends the "open" line and the hello (with its
// token taken out: the hub does not check tokens and should not hold
// them). false: the connection was closed with 4012.
func (c *wsConn) openHub(h *webproto.Hello) bool {
	dctx, cancel := context.WithTimeout(c.ctx, c.s.cfg.HubWait)
	hub, err := c.s.cfg.Dial(dctx)
	cancel()
	if err != nil {
		c.close(webproto.CloseHubGone)
		return false
	}
	c.hubW = bufio.NewWriterSize(hub, 64<<10)
	c.hubSetMu.Lock()
	c.hub = hub
	gone := c.ended
	c.hubSetMu.Unlock()
	if gone { // closed while dialling (CloseAll)
		_ = hub.Close()
		return false
	}
	open, err1 := webproto.Encode(&webproto.Open{T: webproto.KindOpen, Conn: c.id,
		Role: hubRole(c.sess.Role), Device: c.sess.Device, Name: h.DeviceName})
	hello := *h
	hello.Token = ""
	fwd, err2 := webproto.Encode(&hello)
	// A project hub (MOB-50) gets the same hello without the resume:
	// the seqs are the home hub's.
	side := hello
	side.Resume = nil
	c.name = h.DeviceName
	if b, err := webproto.Encode(&side); err == nil {
		c.sideHello = b
	}
	if err1 != nil || err2 != nil || !c.toHub(open) || !c.toHub(fwd) {
		c.close(webproto.CloseHubGone)
		return false
	}
	return true
}

// hubRole is the hub's name for a session role. Anything unknown is a
// viewer: the hub then refuses every op that changes something.
func hubRole(r Role) webproto.Role {
	switch r {
	case RoleControl:
		return webproto.RoleController
	case RoleEdit:
		return webproto.RoleEditor
	}
	return webproto.RoleViewer
}

// add registers a connection past hello, or says why not: the gateway
// stops (4009) or MaxViewers browsers are connected already (4005).
func (s *WS) add(c *wsConn) (webproto.CloseCode, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.stopped:
		return webproto.CloseStopped, false
	case len(s.conns) >= s.cfg.MaxViewers:
		return webproto.CloseTooManyViewers, false
	}
	s.conns[c] = struct{}{}
	return 0, true
}

// fromBrowser reads browser messages until the connection ends.
func (c *wsConn) fromBrowser() {
	for {
		typ, b, err := c.ws.Read(c.ctx)
		if err != nil {
			c.close(readEndCode(err))
			return
		}
		if typ != websocket.MessageText {
			if !c.voiceFrame(b) {
				return
			}
			continue
		}
		msg, err := webproto.DecodeClient(b)
		if err != nil {
			c.protoError("bad_message", webproto.ClosePolicy)
			return
		}
		// MOB-50: a frame that names a workspace loses the field before
		// any hub sees it; one for another workspace goes to its hub.
		ws := c.route(msg)
		if frameWS(msg) != "" {
			if b, err = stripWS(msg); err != nil {
				c.close(closeInternal)
				return
			}
		}
		var reqID uint64
		switch m := msg.(type) {
		case *webproto.Hello:
			c.protoError("hello_twice", webproto.ClosePolicy)
			return
		case *webproto.Bye:
			_ = c.toHub(b)
			c.close(webproto.CloseNormal)
			return
		case *webproto.Ping:
			if !c.throttle("", 0) {
				return
			}
			if m.Here {
				c.activity()
			}
		case *webproto.Req:
			switch c.checkReq(m) {
			case reqClosed:
				return
			case reqAnswered:
				continue
			}
			if !c.throttle(m.Op, len(m.Args)) {
				return
			}
			if p, _ := webproto.Lookup(m.Op); p.Gateway || isUnifiedPushOp(m) { // never to the hub
				c.activity()
				c.gatewayOp(m)
				continue
			}
			if !c.sendSlot(m.ID) {
				return
			}
			c.activity()
			reqID = m.ID
		default:
			if !c.throttle("", 0) {
				return
			}
		}
		if ws != "" {
			if !c.toSide(ws, b, reqID) {
				return
			}
			continue
		}
		if !c.toHub(b) {
			c.close(webproto.CloseHubGone)
			return
		}
	}
}

// activity marks the session used now; a session past its own idle or
// max time ends with 4002.
func (c *wsConn) activity() {
	if _, err := c.s.cfg.Tokens.Check(c.token, c.s.cfg.Now()); err != nil {
		crash.Go("web gateway: an expired session", func() { c.close(webproto.CloseTokenExpired) })
		return
	}
	if c.s.cfg.Activity != nil {
		c.s.cfg.Activity()
	}
}

// toHub writes one line to the hub; false when the hub is gone or stalls.
func (c *wsConn) toHub(line []byte) bool {
	c.hubMu.Lock()
	defer c.hubMu.Unlock()
	_ = c.hub.SetWriteDeadline(time.Now().Add(c.s.cfg.HubWait))
	_, _ = c.hubW.Write(line)
	_ = c.hubW.WriteByte('\n')
	return c.hubW.Flush() == nil
}

// fromHub copies hub lines to the browser until either side ends. It
// reads the hub only as fast as the browser takes the lines, so a slow
// browser fills the hub's queue (which resyncs or drops it), never the
// gateway's memory.
func (c *wsConn) fromHub() {
	br := bufio.NewReaderSize(c.hub, 64<<10)
	for {
		line, err := readLine(br, maxHubLine)
		if err != nil {
			c.hubEnded()
			return
		}
		var head struct {
			T    string          `json:"t"`
			ID   uint64          `json:"id"`
			Code json.RawMessage `json:"code"` // a number in bye, a name in err
			WS   string          `json:"ws"`
		}
		if json.Unmarshal(line, &head) != nil {
			c.close(closeInternal)
			return
		}
		// MOB-50: the home hub's meta names the home workspace, so the
		// page knows which ws is "here".
		if head.T == webproto.KindMeta && head.WS == "" && c.s.cfg.Home != "" {
			if out, ok := withWS(line, c.s.cfg.Home); ok {
				line = out
			}
		}
		switch {
		case head.T == webproto.KindErr && head.ID == 0:
			c.hubErr = true // the hub closes this connection next
		case head.T == webproto.KindRes || head.T == webproto.KindErr:
			c.gate.answered(head.ID)
		}
		// A timer, not a write deadline: it records 4008 before the
		// stuck write breaks the link (a frame cannot pass a full socket).
		slow := time.AfterFunc(c.s.cfg.WriteWait, func() { c.end(webproto.CloseSlowClient, false) })
		err = c.ws.Write(c.ctx, websocket.MessageText, line)
		slow.Stop()
		if err != nil {
			c.close(webproto.CloseNormal) // no-op when it was closed first
			return
		}
		if head.T == webproto.KindBye {
			var code webproto.CloseCode
			if json.Unmarshal(head.Code, &code) != nil || code.Reason() == "" { // only codes of the protocol
				code = webproto.CloseNormal
			}
			c.close(code)
			return
		}
	}
}

// hubEnded maps the end of the hub connection to a close code: after an
// error for the connection it was a protocol error (1008); if the hub
// still answers it dropped only this browser, which happens when the
// browser is too slow (4008); else the UI process is gone (4012).
func (c *wsConn) hubEnded() {
	select {
	case <-c.closed:
		return
	default:
	}
	switch {
	case c.hubErr:
		c.close(webproto.ClosePolicy)
	case c.s.hubAlive(c.ctx):
		c.close(webproto.CloseSlowClient)
	default:
		c.close(webproto.CloseHubGone)
	}
}

// hubAlive reports whether the hub takes a new connection. The probe
// sends nothing; the hub drops it quietly.
func (s *WS) hubAlive(ctx context.Context) bool {
	pctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	nc, err := s.cfg.Dial(pctx)
	if err != nil {
		return false
	}
	_ = nc.Close()
	return true
}

// protoError logs a refused browser message by its rule and closes.
func (c *wsConn) protoError(why string, code webproto.CloseCode) {
	_ = c.s.cfg.Audit.Log(Event{Kind: EvProtoError, Conn: c.id, Device: c.sess.Device, Why: why, Code: int(code)})
	c.close(code)
}

// close ends the connection once: the close frame with code, the hub
// connection, the context. Safe from any goroutine.
func (c *wsConn) close(code webproto.CloseCode) { c.end(code, true) }

// end is close; handshake=false drops the link without a close frame
// (for a browser that does not read).
func (c *wsConn) end(code webproto.CloseCode, handshake bool) {
	c.once.Do(func() {
		c.code = code
		close(c.closed)
		c.hubSetMu.Lock()
		c.ended = true
		if c.hub != nil {
			_ = c.hub.Close()
		}
		c.hubSetMu.Unlock()
		c.endSides()
		c.s.mu.Lock()
		_, live := c.s.conns[c]
		delete(c.s.conns, c)
		c.s.mu.Unlock()
		// The close frame first: a cancelled read would drop the link
		// without one, and the page needs the code.
		if handshake {
			_ = c.ws.Close(websocket.StatusCode(code), code.Reason())
		} else {
			_ = c.ws.CloseNow()
		}
		c.cancel()
		if live {
			_ = c.s.cfg.Audit.Log(Event{Kind: EvDisconnect, Conn: c.id, Device: c.sess.Device, Code: int(code)})
		}
	})
}

// readEndCode is the close code for a read that failed: the browser's own
// close code, or 1006 for a link that just broke.
func readEndCode(err error) webproto.CloseCode {
	if st := websocket.CloseStatus(err); st != -1 {
		return webproto.CloseCode(st)
	}
	return webproto.CloseCode(websocket.StatusAbnormalClosure)
}

// connID names one WebSocket for the hub and the audit log.
func connID() (string, error) {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "c-" + hex.EncodeToString(b), nil
}

// errLineTooLong: a hub line over the cap.
var errLineTooLong = errors.New("line too long")

// readLine reads one newline-framed line of at most max bytes (without
// the newline). The result does not alias br's buffer.
func readLine(br *bufio.Reader, max int) ([]byte, error) {
	var buf []byte
	for {
		part, err := br.ReadSlice('\n')
		if len(buf)+len(part) > max+1 {
			return nil, errLineTooLong
		}
		buf = append(buf, part...)
		switch {
		case err == nil:
			return buf[:len(buf)-1], nil
		case !errors.Is(err, bufio.ErrBufferFull):
			return nil, err
		}
	}
}

// isUnifiedPushOp: push.subscribe / push.unsubscribe of kind unifiedpush
// are the gateway's (MOB-32); the webpush kind goes to the hub (MOB-30).
func isUnifiedPushOp(m *webproto.Req) bool {
	return (m.Op == webproto.OpPushSubscribe || m.Op == webproto.OpPushUnsubscribe) &&
		webproto.PushKindOf(m.Args) == webproto.PushUnifiedPush
}
