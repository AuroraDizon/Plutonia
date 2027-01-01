package main

// Pictures from Saturna, the pictures app: on this PC or on a server. Plutonia is paired like any other device,
// with a code that Saturna shows, and only looks and copies. The key it got is in saturna.json.

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type saturnaAt struct {
	URL  string `json:"url"`
	Key  string `json:"key"`
	Name string `json:"name"`
}

var toSaturna = &http.Client{Transport: &http.Transport{DialContext: (&net.Dialer{Timeout: 6 * time.Second}).DialContext, MaxIdleConnsPerHost: 8, ResponseHeaderTimeout: time.Minute},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (a *App) saturnaFile() string { return filepath.Join(a.shelf.dir, "saturna.json") }

func (a *App) saturna() (s saturnaAt) {
	if b, err := os.ReadFile(a.saturnaFile()); err == nil {
		json.Unmarshal(b, &s)
	}
	return
}

func (a *App) saturnaConnect(at, code string) error {
	at = strings.TrimSpace(at)
	if at == "" {
		at = "127.0.0.1"
	}
	if !strings.Contains(at, "://") {
		at = "http://" + at
	}
	u, err := url.Parse(at)
	if err != nil || u.Hostname() == "" || u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("That address isn’t right. It looks like 192.168.1.20.")
	}
	if u.Port() == "" && u.Scheme == "http" {
		u.Host += ":47970"
	}
	base := u.Scheme + "://" + u.Host
	b, _ := json.Marshal(map[string]string{"code": code, "name": "Plutonia Archive"})
	q, _ := http.NewRequest("POST", base+"/api/pair", bytes.NewReader(b))
	q.Header.Set("Authorization", "Bearer")
	r, err := toSaturna.Do(q)
	if err != nil {
		return errors.New("Saturna doesn’t answer there. Is it open, and are other devices let in, in its Settings?")
	}
	defer r.Body.Close()
	var v struct{ Key, Name, Error string }
	json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&v)
	if v.Key == "" {
		if v.Error == "" {
			v.Error = "Something answers there, but it isn’t Saturna."
		}
		return errors.New(v.Error)
	}
	b, _ = json.Marshal(saturnaAt{base, v.Key, v.Name})
	return write(a.saturnaFile(), bytes.NewReader(b), -1)
}

func (a *App) serveSaturna(w http.ResponseWriter, r *http.Request, what string) {
	s := a.saturna()
	switch r.Method + " " + what {
	case "GET ":
		reply(w, map[string]any{"on": s.Key != "", "name": s.Name})
	case "POST connect":
		var q struct{ At, Code string }
		json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&q)
		if err := a.saturnaConnect(q.At, q.Code); err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		reply(w, map[string]bool{"on": true})
	case "POST leave":
		os.Remove(a.saturnaFile())
		reply(w, map[string]bool{"on": false})
	case "GET library", "GET small", "GET view":
		if s.Key == "" {
			http.Error(w, "Saturna isn’t connected.", 409)
			return
		}
		at := s.URL + "/api/" + what
		if id := r.URL.Query().Get("id"); id != "" {
			at += "?id=" + url.QueryEscape(id)
		}
		q, err := http.NewRequestWithContext(r.Context(), "GET", at, nil)
		if err != nil {
			fail(w, err)
			return
		}
		q.Header.Set("Authorization", "Bearer "+s.Key)
		v, err := toSaturna.Do(q)
		if err != nil {
			http.Error(w, "Saturna doesn’t answer now. Is it open?", 502)
			return
		}
		defer v.Body.Close()
		if v.StatusCode == 401 {
			os.Remove(a.saturnaFile())
			http.Error(w, "Saturna doesn’t know Plutonia Archive any more. Connect again.", 409)
			return
		}
		if v.StatusCode != 200 {
			http.Error(w, "Saturna can’t show that one.", 404)
			return
		}
		if what == "small" {
			w.Header().Set("Cache-Control", "private, max-age=86400")
		}
		t := v.Header.Get("Content-Type")
		if what != "library" && !strings.HasPrefix(t, "image/") {
			http.Error(w, "That isn’t a picture.", 404)
			return
		}
		w.Header().Set("Content-Type", t)
		w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
		io.Copy(w, v.Body)
	default:
		http.NotFound(w, r)
	}
}
