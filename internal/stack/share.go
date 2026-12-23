package stack

// Sharing a project. Every project's address is only on this PC
// (127.0.0.1). Shared, it also answers on a port of its own:
//
//   - on your networks: the Wi-Fi or office network, so a phone on the
//     same Wi-Fi opens it (a QR code saves typing), and your Tailscale
//     devices too, if Tailscale is on this PC;
//   - through a public link: a Cloudflare quick tunnel, which needs no
//     account and no router settings, and gives a random
//     https://….trycloudflare.com address that ends when you turn it off.

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"rsc.io/qr"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

// Share is how a project is shared.
type Share struct {
	Network bool `json:"network,omitempty"` // on this PC's networks
	Public  bool `json:"public,omitempty"`  // through a public link
	Port    int  `json:"port,omitempty"`    // its share port, kept
}

const firstSharePort = 8101

// sharePort gives a project its own share port, the same every time.
func (s *Stack) sharePort(name string) int {
	set := s.Settings()
	if p := set.Shares[name].Port; p > 0 {
		return p
	}
	taken := map[int]bool{}
	for _, sh := range set.Shares {
		taken[sh.Port] = true
	}
	p := firstSharePort
	for taken[p] || !freeNow(p) {
		p++
	}
	return p
}

// moveShare gives a shared project another port, when another program has
// its own by now: with it, the web server wouldn't start at all.
func (s *Stack) moveShare(name string) int {
	old := s.Settings().Shares[name]
	s.Update(func(st *Settings) {
		sh := st.Shares[name]
		sh.Port = 0
		st.Shares[name] = sh
	})
	port := s.sharePort(name)
	s.Update(func(st *Settings) {
		sh := st.Shares[name]
		sh.Port = port
		st.Shares[name] = sh
	})
	said, _ := inUse(old.Port, "", "another program")
	say := fmt.Sprintf("%s: %s has a new shared address, with port %d", said, name, port)
	if old.Public {
		s.stopPID("tunnel-" + siteName(name)) // it leads to the old one
		say += "; make its public link again in Share"
	}
	s.note(say + ".")
	return port
}

// SetShare turns a project's sharing on or off (nil leaves it as it is).
func (s *Stack) SetShare(ctx context.Context, name string, network, public *bool, progress Progress) error {
	if o := s.Twin(name); o != "" && (network != nil && *network || public != nil && *public) {
		return SameAddress(name, o)
	}
	port := s.sharePort(name)
	if err := s.Update(func(st *Settings) {
		if st.Shares == nil {
			st.Shares = map[string]Share{}
		}
		sh := st.Shares[name]
		sh.Port = port
		if network != nil {
			sh.Network = *network
		}
		if public != nil {
			sh.Public = *public
		}
		st.Shares[name] = sh
	}); err != nil {
		return err
	}
	if err := s.RefreshWeb(ctx); err != nil {
		return err
	}
	if public != nil {
		done, err := s.oneLink(ctx, name)
		if err != nil {
			return err
		}
		defer done()
		s.stopPID("tunnel-" + siteName(name)) // (not another project's: shop's name starts shop-admin's too)
		if *public {
			return s.startTunnel(ctx, name, progress)
		}
	}
	return nil
}

// oneLink has one job at a time start or end a project's public link.
func (s *Stack) oneLink(ctx context.Context, name string) (done func(), err error) {
	return s.alone(ctx, "link-"+siteName(name), nil)
}

// startTunnel opens a public link through a Cloudflare quick tunnel,
// installing cloudflared first if need be. It leads to the port the web
// server, which runs, has for the project now: starting, it may have moved
// it (see moveShare), and the old one is another program's.
func (s *Stack) startTunnel(ctx context.Context, name string, progress Progress) error {
	t, err := catalog.Get("cloudflared")
	if err != nil {
		return err
	}
	v, err := s.ensureTool(ctx, t, "", progress)
	if err != nil {
		return err
	}
	port := s.Settings().Shares[name].Port
	log := s.logFile("tunnel-" + siteName(name))
	os.Remove(log) // the link is in it: start afresh
	if err := s.spawn("tunnel-"+siteName(name), nil, filepath.Join(s.ToolDir("cloudflared", v), "cloudflared"+exeSuffix),
		"tunnel", "--no-autoupdate", "--url", "http://127.0.0.1:"+strconv.Itoa(port)); err != nil {
		return err
	}
	for i := 0; i < 60; i++ {
		if u := tunnelURL(log); u != "" {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	return fmt.Errorf("Cloudflare didn't give a link within 30 seconds: %s", lastLines(stripANSI(tail(log, 2000)), 2))
}

var tunnelRe = regexp.MustCompile(`https://[a-z0-9-]+\.trycloudflare\.com`)

func tunnelURL(log string) string {
	all := tunnelRe.FindAllString(tail(log, 64<<10), -1)
	if len(all) == 0 {
		return ""
	}
	return all[len(all)-1]
}

// ShareState is how a project is shared, with its addresses.
type ShareState struct {
	Network bool `json:"network"`
	Public  bool `json:"public"`
	Port    int  `json:"port,omitempty"`
	// LAN are its addresses on this PC's networks; Tailnet its Tailscale one.
	LAN     []string `json:"lan,omitempty"`
	Tailnet string   `json:"tailnet,omitempty"`
	// Tailscale: installed on this PC (and signed in).
	Tailscale bool   `json:"tailscale"`
	PublicURL string `json:"publicUrl,omitempty"`
	// PublicDown: on, but the tunnel isn't running (after a restart, say).
	PublicDown bool `json:"publicDown,omitempty"`
	// QR is an SVG of the address a phone would open.
	QR    string `json:"qr,omitempty"`
	QRFor string `json:"qrFor,omitempty"`
}

// ShareStatus is how a project is shared.
func (s *Stack) ShareStatus(name string) ShareState {
	sh := s.Settings().Shares[name]
	st := ShareState{Network: sh.Network, Public: sh.Public, Port: sh.Port}
	ts := tailscale()
	st.Tailscale = ts.dns != ""
	if sh.Network && sh.Port > 0 {
		for _, ip := range lanIPs() {
			st.LAN = append(st.LAN, fmt.Sprintf("http://%s:%d", ip, sh.Port))
		}
		if ts.dns != "" {
			st.Tailnet = fmt.Sprintf("http://%s:%d", ts.dns, sh.Port)
		}
	}
	if sh.Public {
		if s.pidAlive("tunnel-" + siteName(name)) {
			st.PublicURL = tunnelURL(s.logFile("tunnel-" + siteName(name)))
		} else {
			st.PublicDown = true
		}
	}
	switch {
	case st.PublicURL != "":
		st.QRFor = st.PublicURL
	case len(st.LAN) > 0:
		st.QRFor = st.LAN[0]
	}
	if st.QRFor != "" {
		st.QR = qrSVG(st.QRFor)
	}
	return st
}

// ResumeShares starts the public links that are on, whenever the web server
// has started: until then, who knows what they'd lead to. (Their addresses
// change: Cloudflare gives a new one each time.)
func (s *Stack) ResumeShares(ctx context.Context) {
	web := func() int { return livePID(filepath.Join(s.Root, "run", "caddy.pid")) }
	for last := 0; ; {
		if pid := web(); pid != 0 && pid != last {
			s.oneService()() // (its start may not be over, or go wrong)
			if web() == pid {
				last = pid
				for name := range s.Settings().Shares {
					if done, err := s.oneLink(ctx, name); err == nil {
						if s.linkDown(name) {
							s.startTunnel(ctx, name, nil)
						}
						done()
					}
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

// linkDown says that a project's public link is on, and doesn't run.
func (s *Stack) linkDown(name string) bool {
	return s.Settings().Shares[name].Public && !s.pidAlive("tunnel-"+siteName(name)) && fileExists(s.ProjectDir(name))
}

// lanIPs are this PC's addresses on its real networks (Wi-Fi, Ethernet),
// not on virtual ones (WSL, Hyper-V, VirtualBox, VPNs).
func lanIPs() []string {
	ifs, _ := net.Interfaces()
	var out []string
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		n := strings.ToLower(ifc.Name)
		if strings.Contains(n, "vethernet") || strings.Contains(n, "wsl") || strings.Contains(n, "virtual") || strings.Contains(n, "vmware") ||
			strings.Contains(n, "hyper-v") || strings.Contains(n, "tailscale") || strings.Contains(n, "docker") || strings.Contains(n, "vpn") || !realNetwork(n) {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok || ipn.IP.To4() == nil || !ipn.IP.IsPrivate() {
				continue
			}
			out = append(out, ipn.IP.String())
		}
	}
	return out
}

type tsInfo struct {
	dns string
	at  time.Time
}

var (
	tsMu    sync.Mutex
	tsCache tsInfo
)

// tailscale is this PC's Tailscale name, if Tailscale is on (asked at most
// every 30 seconds).
func tailscale() tsInfo {
	tsMu.Lock()
	defer tsMu.Unlock()
	if time.Since(tsCache.at) < 30*time.Second {
		return tsCache
	}
	tsCache = tsInfo{at: time.Now()}
	exe := tailscaleProgram()
	if !fileExists(exe) {
		p, err := lookPath("tailscale")
		if err != nil {
			return tsCache
		}
		exe = p
	}
	cmd := exec.Command(exe, "status", "--json")
	hide(cmd)
	out, err := cmd.Output()
	if err != nil {
		return tsCache
	}
	var st struct {
		BackendState string
		Self         struct{ DNSName string }
	}
	if json.Unmarshal(out, &st) == nil && st.BackendState == "Running" {
		tsCache.dns = strings.TrimSuffix(st.Self.DNSName, ".")
	}
	return tsCache
}

// qrSVG draws a QR code for text, black on white, with its quiet zone.
func qrSVG(text string) string {
	c, err := qr.Encode(text, qr.M)
	if err != nil {
		return ""
	}
	n := c.Size + 8
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges"><rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="`, n, n, n, n)
	for y := 0; y < c.Size; y++ {
		for x := 0; x < c.Size; x++ {
			if c.Black(x, y) {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x+4, y+4)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String()
}
