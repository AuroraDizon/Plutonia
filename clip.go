package main

// Saving a web page into a bible. The page asks for what's at an address and makes a tidy page of it itself
// (web/clip.js); or Edge prints the whole thing to a PDF, exactly as it looks. Only public addresses are
// fetched, so a web page can't point Plutonia at something on the home network.

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"plutonia/synchome"
)

func public(ip net.IP) bool {
	if os.Getenv("PLUTONIA_TEST_WEB") != "" {
		return true
	}
	return ip != nil && ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() && !synchome.Tailscale(ip)
}

var errPrivate = errors.New("That address is on your own network, not on the web.")

var web = &http.Client{
	Timeout: 60 * time.Second,
	Transport: &http.Transport{Proxy: nil, TLSHandshakeTimeout: 15 * time.Second, DialContext: (&net.Dialer{Timeout: 15 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error { // after the name was looked up, so a name can't hide where it leads
			h, _, _ := net.SplitHostPort(address)
			if !public(net.ParseIP(h)) {
				return errPrivate
			}
			return nil
		}}).DialContext},
}

func webAddress(s string) (*url.URL, error) {
	s = strings.TrimSpace(s)
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" || !strings.Contains(u.Host, ".") {
		return nil, errors.New("That doesn't look like a web address.")
	}
	u.User = nil
	return u, nil
}

func fetchWeb(w http.ResponseWriter, r *http.Request) {
	u, err := webAddress(r.URL.Query().Get("at"))
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	q, _ := http.NewRequestWithContext(r.Context(), "GET", u.String(), nil)
	q.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36")
	q.Header.Set("Accept", "text/html,application/xhtml+xml,image/avif,image/webp,*/*;q=0.8")
	q.Header.Set("Accept-Language", "en-US,en;q=0.8")
	a, err := web.Do(q)
	if errors.Is(err, errPrivate) {
		http.Error(w, errPrivate.Error(), 403)
		return
	}
	if err != nil {
		http.Error(w, "The website didn't answer.", 502)
		return
	}
	defer a.Body.Close()
	if a.StatusCode != 200 {
		http.Error(w, "The website answered: "+a.Status, 502)
		return
	}
	b, err := io.ReadAll(io.LimitReader(a.Body, 60<<20+1))
	if err != nil || len(b) > 60<<20 {
		http.Error(w, "That's too big, or it didn't arrive whole.", 502)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Type", a.Header.Get("Content-Type"))
	w.Header().Set("X-Final", url.PathEscape(a.Request.URL.String()))
	w.Write(b)
}

func (a *App) printWeb(ctx context.Context, address string) (sum string, size int64, err error) {
	u, err := webAddress(address)
	if err != nil {
		return
	}
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip", u.Hostname())
	if err != nil {
		return "", 0, errors.New("The website didn't answer.")
	}
	for _, ip := range ips {
		if !public(ip) {
			return "", 0, errPrivate
		}
	}
	exe := browser()
	if exe == "" {
		return "", 0, errors.New("This needs Microsoft Edge or Google Chrome.")
	}
	dir, err := os.MkdirTemp("", "plutonia-web-")
	if err != nil {
		return
	}
	defer func() { // the browser lets go of its files a moment after it's done
		go func() {
			for range 40 {
				if os.RemoveAll(dir) == nil {
					return
				}
				time.Sleep(250 * time.Millisecond)
			}
		}()
	}()
	out := filepath.Join(dir, "page.pdf")
	ctx, stop := context.WithTimeout(ctx, 2*time.Minute)
	defer stop()
	c := exec.CommandContext(ctx, exe, "--headless", "--disable-gpu", "--no-first-run", "--disable-extensions", "--disable-sync", "--user-data-dir="+filepath.Join(dir, "profile"),
		"--no-pdf-header-footer", "--virtual-time-budget=12000", "--print-to-pdf="+out, u.String())
	quiet(c)
	if err = c.Run(); err != nil {
		return "", 0, errors.New("The page couldn't be made into a PDF.")
	}
	f, err := os.Open(out)
	if err != nil {
		return "", 0, errors.New("The page couldn't be made into a PDF.")
	}
	defer f.Close()
	return a.shelf.take(f, "pdf", "")
}
