package stack

// Pulse: what your projects do, as it happens. Once a second it reads what
// was added to the web server's visit log, PHP's error log and each dev
// server's output, and every few seconds asks Mailpit for new mail. Only
// what's new since OWN DevKit started shows; nothing is kept elsewhere.

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/project"
)

// Event is one thing that happened.
type Event struct {
	Seq   int64  `json:"seq"`
	T     string `json:"t"`     // 12:04:31
	Kind  string `json:"kind"`  // GET, POST, mail, warn, error, vite, web...
	App   string `json:"app"`   // the project
	Text  string `json:"text"`  // /cart, the mail's subject, the message
	Tail  string `json:"tail"`  // 200 · 38 ms
	Level string `json:"level"` // ok, info, warn, error
}

// Pulse keeps the last events.
type Pulse struct {
	mu      sync.Mutex
	seq     int64
	events  []Event
	offsets map[string]int64
	mail    map[string]bool
	mailAt  time.Time
	mailed  bool // Mailpit's messages so far are noted
	started bool
}

const pulseKeep = 600

func (p *Pulse) add(e Event) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.seq++
	e.Seq = p.seq
	if e.T == "" {
		e.T = time.Now().Format("15:04:05")
	}
	p.events = append(p.events, e)
	if len(p.events) > pulseKeep {
		p.events = p.events[len(p.events)-pulseKeep:]
	}
}

// Since is every event after seq (the newest last).
func (p *Pulse) Since(seq int64) []Event {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := []Event{}
	for _, e := range p.events {
		if e.Seq > seq {
			out = append(out, e)
		}
	}
	return out
}

var pulseOnce sync.Once
var thePulse = &Pulse{offsets: map[string]int64{}, mail: map[string]bool{}}

// Pulse is OWN DevKit's live feed.
func (s *Stack) Pulse() *Pulse { return thePulse }

// RunPulse gathers events until ctx ends.
func (s *Stack) RunPulse(ctx context.Context) {
	pulseOnce.Do(func() {
		go func() {
			for {
				s.gather()
				select {
				case <-ctx.Done():
					return
				case <-time.After(time.Second):
				}
			}
		}()
	})
}

// readNew is what was added to a file since the last look; the first look
// only takes note of where the file ends.
func (p *Pulse) readNew(path string, first bool) []string {
	st, err := os.Stat(path)
	if err != nil {
		return nil
	}
	off, seen := p.offsets[path]
	if !seen && first {
		p.offsets[path] = st.Size()
		return nil
	}
	if st.Size() < off { // rolled over
		off = 0
	}
	if st.Size() == off {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	f.Seek(off, io.SeekStart)
	data, _ := io.ReadAll(io.LimitReader(f, 256<<10))
	// only whole lines
	end := strings.LastIndexByte(string(data), '\n')
	if end < 0 {
		return nil
	}
	p.offsets[path] = off + int64(end) + 1
	return strings.Split(string(data[:end]), "\n")
}

func (s *Stack) gather() {
	p := thePulse
	first := !p.started
	p.started = true
	sites := map[string]string{} // host → project
	ports := map[string]string{} // share port → project
	var infos []project.Info
	for host, name := range owners(s.Projects()) {
		sites[host+".localhost"] = name
	}
	for _, in := range project.Scan(s.Settings().Projects) {
		infos = append(infos, in)
	}
	for name, sh := range s.Settings().Shares {
		if sh.Port > 0 {
			ports[strconv.Itoa(sh.Port)] = name
		}
		// a visit through the public link comes by the tunnel's name
		if sh.Public {
			if u := tunnelURL(s.logFile("tunnel-" + siteName(name))); u != "" {
				sites[strings.TrimPrefix(u, "https://")] = name
			}
		}
	}
	// visits
	for _, line := range p.readNew(filepath.Join(s.DataDir("caddy"), "access.log"), first) {
		if e, ok := visit(line, sites, ports); ok {
			p.add(e)
		}
	}
	// PHP's warnings and errors
	for _, line := range p.readNew(s.logFile("php-errors"), first) {
		if e, ok := phpError(line, infos); ok {
			p.add(e)
		}
	}
	// dev servers' output
	for _, in := range infos {
		for _, c := range in.Dev {
			lines := p.readNew(s.projectLog(in.Name, c.Name), first)
			if len(lines) > 40 {
				lines = lines[len(lines)-40:]
			}
			for _, line := range lines {
				line = strings.TrimSpace(stripANSI(line))
				if line == "" || strings.HasPrefix(line, "$ ") || strings.HasPrefix(line, ">") {
					continue
				}
				p.add(Event{Kind: c.Name, App: in.Name, Text: clip(line, 220), Level: levelOf(line)})
			}
		}
	}
	// mail caught by Mailpit
	if time.Since(p.mailAt) > 3*time.Second {
		p.mailAt = time.Now()
		if t, err := catalog.Get("mailpit"); err == nil && s.ours(t) {
			s.newMail(p, inboxPort(s.portOf(t)))
		}
	}
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

var (
	errWord  = regexp.MustCompile(`(?i)\b(error|failed|fatal|exception|panic)\b`)
	warnWord = regexp.MustCompile(`(?i)\b(warn|warning|deprecated)\b`)
)

func levelOf(line string) string {
	switch {
	case errWord.MatchString(line):
		return "error"
	case warnWord.MatchString(line):
		return "warn"
	}
	return "info"
}

// assets aren't news: pages, forms and API calls are.
var assetRe = regexp.MustCompile(`(?i)\.(css|js|mjs|map|png|jpe?g|gif|webp|avif|svg|ico|woff2?|ttf|otf)(\?|$)|^/(@vite|@fs|@id|node_modules|_next/static|_next/webpack|__vite|build/assets)/|/favicon\.ico$`)

func visit(line string, sites, ports map[string]string) (Event, bool) {
	var v struct {
		TS      float64 `json:"ts"`
		Status  int     `json:"status"`
		Dur     float64 `json:"duration"`
		Request struct {
			Method string `json:"method"`
			Host   string `json:"host"`
			URI    string `json:"uri"`
		} `json:"request"`
	}
	if json.Unmarshal([]byte(line), &v) != nil || v.Request.Method == "" {
		return Event{}, false
	}
	if assetRe.MatchString(v.Request.URI) && v.Status < 400 {
		return Event{}, false
	}
	host := v.Request.Host
	app := sites[strings.Split(host, ":")[0]]
	if app == "" {
		if _, port, ok := strings.Cut(host, ":"); ok {
			app = ports[port]
		}
	}
	if app == "" {
		app = host
	}
	level := "ok"
	switch {
	case v.Status >= 500:
		level = "error"
	case v.Status >= 400:
		level = "warn"
	}
	e := Event{Kind: v.Request.Method, App: app, Text: clip(v.Request.URI, 160), Level: level,
		Tail: fmt.Sprintf("%d · %d ms", v.Status, int(v.Dur*1000))}
	if v.TS > 0 {
		e.T = time.Unix(int64(v.TS), 0).Format("15:04:05")
	}
	return e, true
}

// [01-Dec-2026 12:04:35 UTC] PHP Warning:  Undefined array key "qty" in C:\...\CartService.php on line 42
var phpLineRe = regexp.MustCompile(`^\[[^\]]*?(\d\d:\d\d:\d\d)[^\]]*\]\s+PHP\s+([A-Za-z ]+?):\s+(.*?)(?:\s+in\s+(.+?)\s+on line\s+(\d+))?\s*$`)

func phpError(line string, infos []project.Info) (Event, bool) {
	m := phpLineRe.FindStringSubmatch(strings.TrimSpace(line))
	if m == nil {
		return Event{}, false
	}
	level, kind := "warn", "warn"
	if strings.Contains(strings.ToLower(m[2]), "fatal") || strings.Contains(strings.ToLower(m[2]), "parse") {
		level, kind = "error", "error"
	}
	app := "php"
	file := m[4]
	for _, in := range infos {
		if file != "" && strings.HasPrefix(strings.ToLower(filepath.Clean(file)), strings.ToLower(filepath.Clean(in.Dir))+string(filepath.Separator)) {
			app = in.Name
			if rel, err := filepath.Rel(in.Dir, file); err == nil {
				file = filepath.ToSlash(rel)
			}
		}
	}
	text := "PHP " + m[2] + ": " + m[3]
	tail := ""
	if file != "" {
		tail = filepath.Base(file) + ":" + m[5]
	}
	// (PHP stamps its log in its own time zone, UTC here; the line was just written)
	return Event{Kind: kind, App: app, Text: clip(text, 220), Tail: tail, Level: level}, true
}

// newMail asks Mailpit for the latest messages; the first look only takes
// note of what's already there.
func (s *Stack) newMail(p *Pulse, port int) {
	c := &http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/api/v1/messages?limit=20", port))
	if err != nil {
		return
	}
	defer resp.Body.Close()
	var r struct {
		Messages []struct {
			ID      string `json:"ID"`
			Subject string `json:"Subject"`
			To      []struct {
				Address string `json:"Address"`
			} `json:"To"`
		} `json:"messages"`
	}
	if json.NewDecoder(bufio.NewReader(io.LimitReader(resp.Body, 1<<20))).Decode(&r) != nil {
		return
	}
	if !p.mailed {
		for _, m := range r.Messages {
			p.mail[m.ID] = true
		}
		p.mailed = true
		return
	}
	for i := len(r.Messages) - 1; i >= 0; i-- {
		m := r.Messages[i]
		if p.mail[m.ID] {
			continue
		}
		p.mail[m.ID] = true
		to := ""
		if len(m.To) > 0 {
			to = " → " + m.To[0].Address
		}
		p.add(Event{Kind: "mail", App: "Mailpit", Text: clip(m.Subject+to, 200), Tail: "caught", Level: "info"})
	}
}
