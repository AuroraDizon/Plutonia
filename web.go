package main

// What Plutonia's window asks for: a small web server only this computer can reach, only with the
// key handed to Plutonia's own window.

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"plutonia/synchome"
)

//go:embed web
var webFS embed.FS

type App struct {
	shelf   Shelf
	updates *synchome.Fresh // updates from the home server
	home    *synchome.Home  // the switch "Use this PC to sync my devices"
	docs    string          // Documents\\Plutonia, for copies
	bring   importer
	port    int
	token   string

	mu      sync.Mutex
	tickets map[string]time.Time
	windows map[chan struct{}]bool
	seen    time.Time // when the last window left (or the app started)
	files   []string  // everything opened with Plutonia since it started
	fresh   []int     // the ones the window hasn't been told about
}

func newID(n int) string { b := make([]byte, n); rand.Read(b); return hex.EncodeToString(b) }

func newApp(dir, docs string) *App {
	return &App{home: synchome.NewHome(), shelf: Shelf{dir: dir}, docs: filepath.Join(docs, "Plutonia"), token: newID(24), tickets: map[string]time.Time{}, windows: map[chan struct{}]bool{}, seen: time.Now().Add(time.Minute)}
}

type pong struct {
	Open bool
	URL  string
}

func (s session) ping(files []string) (v pong, ok bool) {
	b, _ := json.Marshal(files)
	req, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/ping", s.Port), bytes.NewReader(b))
	req.Header.Set("X-Plutonia", s.Token)
	cl := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{}}
	r, err := cl.Do(req)
	if err != nil {
		return v, false
	}
	defer r.Body.Close()
	return v, r.StatusCode == 200 && json.NewDecoder(r.Body).Decode(&v) == nil
}

func (a *App) addIncoming(files []string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, f := range files {
		a.fresh = append(a.fresh, len(a.files))
		a.files = append(a.files, f)
	}
	for w := range a.windows {
		select {
		case w <- struct{}{}:
		default:
		}
	}
}

func (a *App) idle(d time.Duration) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.windows) == 0 && time.Since(a.seen) > d
}

// ticket makes an address that lets one window in, once.
func (a *App) ticket() string {
	t := newID(20)
	a.mu.Lock()
	a.tickets[t] = time.Now()
	a.mu.Unlock()
	return a.origin() + "/enter?t=" + t
}

func (a *App) origin() string { return fmt.Sprintf("http://127.0.0.1:%d", a.port) }
func (a *App) cookie() string { return fmt.Sprintf("plutonia_%d", a.port) }

func same(x, y string) bool { return subtle.ConstantTimeCompare([]byte(x), []byte(y)) == 1 }

func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data: blob:; connect-src 'self' data: blob:; worker-src 'self' blob:; object-src 'none'; media-src 'self' blob:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	// a web page somewhere else can't reach in under another name
	if r.Host != fmt.Sprintf("127.0.0.1:%d", a.port) {
		http.Error(w, "Plutonia Archive only answers on this computer.", 403)
		return
	}
	switch p := r.URL.Path; {
	case p == "/ping":
		if !same(r.Header.Get("X-Plutonia"), a.token) {
			http.Error(w, "no", 403)
			return
		}
		var files []string
		json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&files)
		a.addIncoming(files)
		a.mu.Lock()
		v := pong{Open: len(a.windows) > 0}
		a.mu.Unlock()
		if !v.Open {
			v.URL = a.ticket()
		}
		reply(w, v)
	case p == "/enter":
		t := r.URL.Query().Get("t")
		a.mu.Lock()
		at, ok := a.tickets[t]
		delete(a.tickets, t)
		a.mu.Unlock()
		if ok && time.Since(at) < 2*time.Minute {
			http.SetCookie(w, &http.Cookie{Name: a.cookie(), Value: a.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		}
		http.Redirect(w, r, "/", http.StatusFound)
	case strings.HasPrefix(p, "/_"):
		c, err := r.Cookie(a.cookie())
		if err != nil || !same(c.Value, a.token) {
			http.Error(w, "Open Plutonia Archive from its icon to get in.", 401)
			return
		}
		// other programs on this computer have pages too (same address, other port): only ours may ask
		if o := r.Header.Get("Origin"); o != a.origin() && !(o == "" && r.Header.Get("Sec-Fetch-Site") == "same-origin") {
			http.Error(w, "Not from Plutonia Archive's window.", 403)
			return
		}
		a.files_(w, r, p)
	default:
		static(w, r)
	}
}

func fail(w http.ResponseWriter, err error) {
	code := 500
	if os.IsNotExist(err) {
		code = 404
	}
	http.Error(w, err.Error(), code)
}

func (a *App) files_(w http.ResponseWriter, r *http.Request, p string) {
	s := &a.shelf
	switch {
	case p == "/_live": // held open by the window for as long as it lives
		a.live(w, r)
	case p == "/_in/":
		a.mu.Lock()
		out := []map[string]string{}
		for _, i := range a.fresh {
			n := filepath.Base(a.files[i])
			out = append(out, map[string]string{"id": strconv.Itoa(i), "name": n, "type": kind(n)})
		}
		a.fresh = nil
		a.mu.Unlock()
		reply(w, out)
	case strings.HasPrefix(p, "/_in/"):
		i, err := strconv.Atoi(p[5:])
		a.mu.Lock()
		name := ""
		if err == nil && i >= 0 && i < len(a.files) {
			name = a.files[i]
		}
		a.mu.Unlock()
		send(w, name)
	case p == "/_update":
		a.updates.ServeHTTP(w, r)
	case p == "/_home" || p == "/_find":
		a.home.ServeHTTP(w, r)
	case p == "/_net":
		passOn(w, r)
	case p == "/_nets":
		passMany(w, r)
	case p == "/_near":
		serveNearby(w, r)
	case p == "/_saturna" || strings.HasPrefix(p, "/_saturna/"):
		a.serveSaturna(w, r, strings.TrimPrefix(strings.TrimPrefix(p, "/_saturna"), "/"))
	case p == "/_vaults":
		reply(w, vaults())
	case p == "/_pick":
		reply(w, map[string]string{"path": pickFolder("Choose a folder of notes")})
	case p == "/_look":
		v, err := lookAt(r.URL.Query().Get("path"))
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, v)
	case p == "/_import":
		if r.Method == "POST" {
			var q struct {
				Path, Bible string
				Folders     []string
			}
			if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
				fail(w, err)
				return
			}
			if err := a.bring.start(s, q.Path, q.Bible, q.Folders); err != nil {
				fail(w, err)
				return
			}
		}
		reply(w, a.bring.state())
	case p == "/_web":
		fetchWeb(w, r)
	case p == "/_webpdf" && r.Method == "POST":
		sum, size, err := a.printWeb(r.Context(), r.URL.Query().Get("at"))
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, map[string]any{"file": sum, "ext": "pdf", "size": size})
	case p == "/_export" && r.Method == "POST":
		id := r.URL.Query().Get("id")
		if !goodID.MatchString(id) {
			http.Error(w, "bad name", 400)
			return
		}
		at, err := s.export(id, a.docs)
		if at == "" {
			fail(w, err)
			return
		}
		showInFolder(at)
		v := map[string]string{"at": at}
		if err != nil {
			v["note"] = err.Error()
		}
		reply(w, v)
	case (p == "/_open" || p == "/_copy") && r.Method == "POST":
		var q struct{ File, Ext, Title string }
		json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&q)
		from := s.file(q.File + "." + q.Ext)
		if from == "" || kinds[q.Ext] == "" { // so never a program
			http.Error(w, "bad name", 400)
			return
		}
		// other programs get a copy: what's in the bible stays as it is
		dir := filepath.Join(a.docs, "Copies")
		if p == "/_open" {
			dir = filepath.Join(os.TempDir(), "Plutonia open")
		}
		to := spot(dir, strings.TrimSuffix(fileName(q.Title, "File"), "."+q.Ext), "."+q.Ext)
		if err := copyTo(from, to); err != nil {
			fail(w, err)
			return
		}
		if p == "/_open" {
			openFile(to)
		} else {
			showInFolder(to)
		}
		reply(w, map[string]string{"at": to})
	case p == "/_files" && r.Method == "POST":
		sum, size, err := s.take(r.Body, r.URL.Query().Get("ext"), r.URL.Query().Get("sum"))
		if err == nil && r.ContentLength >= 0 && size != r.ContentLength {
			err = fmt.Errorf("the file didn't arrive whole")
		}
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, map[string]any{"file": sum, "size": size})
	case p == "/_files/": // which ones are here
		l := []string{}
		es, _ := os.ReadDir(filepath.Join(s.dir, "files"))
		for _, e := range es {
			if goodFile.MatchString(e.Name()) {
				l = append(l, e.Name())
			}
		}
		reply(w, l)
	case strings.HasPrefix(p, "/_files/"):
		at := s.file(p[8:])
		if at == "" {
			http.Error(w, "bad name", 400)
			return
		}
		still(w, r, at)
	case strings.HasPrefix(p, "/_view/"):
		if !goodView.MatchString(p[7:]) {
			http.Error(w, "bad name", 400)
			return
		}
		at := filepath.Join(s.dir, "view", p[7:])
		if r.Method == "PUT" {
			if err := write(at, http.MaxBytesReader(w, r.Body, 40<<20), r.ContentLength); err != nil {
				fail(w, err)
			}
			return
		}
		still(w, r, at)
	case strings.HasPrefix(p, "/_old/"): // older versions of a page: a list, or one of them
		q := strings.Split(p[6:], "/")
		if len(q) < 2 || len(q) > 3 || !goodID.MatchString(q[0]) || !goodID.MatchString(q[1]) || len(q) == 3 && !goodID.MatchString(q[2]) {
			http.Error(w, "bad name", 400)
			return
		}
		dir := filepath.Join(s.bibles(), q[0], "history", q[1])
		if len(q) == 2 {
			l := versions(dir)
			if l == nil {
				l = []int64{}
			}
			reply(w, l)
			return
		}
		send(w, filepath.Join(dir, q[2]+".json"))
	case strings.HasPrefix(p, "/_data/"):
		name := p[7:]
		if name == "" && r.Method == "GET" {
			reply(w, s.list())
			return
		}
		if id, k, ok := strings.Cut(name, "/"); ok && goodID.MatchString(id) && (k == "pages" || k == "base") && r.Method == "GET" {
			w.Header().Set("Content-Type", "application/json")
			if err := s.folder(id, k, w); err != nil {
				fail(w, err)
			}
			return
		}
		at := s.path(name)
		if at == "" {
			http.Error(w, "bad name", 400)
			return
		}
		switch r.Method {
		case "GET":
			send(w, at)
		case "DELETE":
			if !strings.Contains(name, "/base/") {
				http.Error(w, "no", 405)
			} else if err := os.Remove(at); err != nil && !os.IsNotExist(err) {
				fail(w, err)
			}
		case "PUT":
			if r.ContentLength < 0 {
				http.Error(w, "no length", 411)
				return
			}
			s.keepOld(name)
			if err := write(at, r.Body, r.ContentLength); err != nil {
				fail(w, err)
			}
		}
	default:
		http.NotFound(w, r)
	}
}

func (a *App) live(w http.ResponseWriter, r *http.Request) {
	f, ok := w.(http.Flusher)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	c := make(chan struct{}, 1)
	a.mu.Lock()
	a.windows[c] = true
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.windows, c)
		a.seen = time.Now()
		a.mu.Unlock()
	}()
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	io.WriteString(w, ": here\n\n")
	f.Flush()
	for {
		var err error
		select {
		case <-r.Context().Done():
			return
		case <-c:
			_, err = io.WriteString(w, "data: files\n\n")
		case <-tick.C:
			_, err = io.WriteString(w, ": still here\n\n")
		}
		if err != nil {
			return
		}
		f.Flush()
	}
}

func send(w http.ResponseWriter, name string) {
	f, err := os.Open(name)
	if err != nil {
		fail(w, err)
		return
	}
	defer f.Close()
	i, err := f.Stat()
	if err != nil || i.IsDir() {
		http.NotFound(w, nil)
		return
	}
	w.Header().Set("Content-Type", kind(name))
	w.Header().Set("Content-Length", strconv.FormatInt(i.Size(), 10))
	io.Copy(w, f)
}

// not from the PC's registry, which can be wrong
func kind(name string) string {
	t := map[string]string{".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8", ".html": "text/html; charset=utf-8", ".json": "application/json",
		".woff2": "font/woff2", ".ttf": "font/ttf", ".png": "image/png", ".webp": "image/webp", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".bmp": "image/bmp", ".pdf": "application/pdf", ".svg": "image/svg+xml", ".avif": "image/avif", ".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".wav": "audio/wav", ".ogg": "audio/ogg", ".flac": "audio/flac", ".txt": "text/plain; charset=utf-8"}[strings.ToLower(filepath.Ext(name))]
	if t == "" {
		return "application/octet-stream"
	}
	return t
}

func static(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}
	b, err := fs.ReadFile(webFS, "web/"+name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", kind(name))
	w.Write(b)
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// still sends something that never changes: its name says what's in it.
func still(w http.ResponseWriter, r *http.Request, at string) {
	f, err := os.Open(at)
	if err != nil {
		fail(w, err)
		return
	}
	defer f.Close()
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	w.Header().Set("Content-Type", kind(at))
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'") // a drawing with a program in it stays a drawing
	http.ServeContent(w, r, "", time.Time{}, f)
}
