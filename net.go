package main

// The page may not ask an address on the home network by itself, so its requests to the home
// server (Gravity) go through here. What they carry is already locked.

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

var toServer = &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, MaxIdleConnsPerHost: 40, IdleConnTimeout: 90 * time.Second}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// asked is one request to the home server.
type asked struct {
	Method, URL string
	Headers     map[string]string
	Timeout     int
	Body        []byte
}

// allowed: only a sync server's own addresses, whatever the page asks for.
func (q *asked) allowed() bool {
	u, err := url.Parse(q.URL)
	return err == nil && (u.Path == "/hello" || strings.HasPrefix(u.Path, "/v1/"))
}

// do gives the answer whole or not at all; its headers as JSON.
func (q *asked) do(ctx context.Context) (status int, head, body []byte, err error) {
	ctx, stop := context.WithTimeout(ctx, time.Duration(min(max(q.Timeout, 1000), 600000))*time.Millisecond)
	defer stop()
	req, err := http.NewRequestWithContext(ctx, q.Method, q.URL, bytes.NewReader(q.Body))
	if err != nil {
		return
	}
	for k, v := range q.Headers {
		req.Header.Set(k, v)
	}
	a, err := toServer.Do(req)
	if err != nil {
		return
	}
	defer a.Body.Close()
	if body, err = io.ReadAll(a.Body); err != nil {
		return
	}
	h := map[string]string{}
	for k := range a.Header {
		h[strings.ToLower(k)] = a.Header.Get(k)
	}
	head, err = json.Marshal(h)
	return a.StatusCode, head, body, err
}

func passOn(w http.ResponseWriter, r *http.Request) {
	var q asked
	to, err := url.QueryUnescape(strings.ReplaceAll(r.Header.Get("X-To"), "+", "%2B"))
	if err == nil {
		err = json.Unmarshal([]byte(to), &q)
	}
	if err != nil || r.Method != "POST" || !q.allowed() {
		http.Error(w, "bad request", 400)
		return
	}
	if q.Body, err = io.ReadAll(r.Body); err != nil {
		return
	}
	status, head, body, err := q.do(r.Context())
	if err != nil {
		http.Error(w, err.Error(), 502)
		return
	}
	w.Header().Set("X-Status", strconv.Itoa(status))
	w.Header().Set("X-Headers", url.PathEscape(string(head)))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Write(body)
}

// passMany does many small requests at once. Each answer is written as soon as it's there: its number, status (0: no
// answer) and the lengths of its headers and body, four bytes each, and then those two.
func passMany(w http.ResponseWriter, r *http.Request) {
	var l []asked
	if r.Method != "POST" || json.NewDecoder(io.LimitReader(r.Body, 64<<20)).Decode(&l) != nil || len(l) > 64 {
		http.Error(w, "bad request", 400)
		return
	}
	for i := range l {
		if !l[i].allowed() {
			http.Error(w, "bad request", 400)
			return
		}
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	var mu sync.Mutex
	var all sync.WaitGroup
	turn := make(chan struct{}, 20)
	for i := range l {
		all.Add(1)
		go func() {
			defer all.Done()
			turn <- struct{}{}
			defer func() { <-turn }()
			status, head, body, err := l[i].do(r.Context())
			if err != nil {
				status, head, body = 0, nil, nil
			}
			b := make([]byte, 0, 16)
			for _, n := range []int{i, status, len(head), len(body)} {
				b = binary.BigEndian.AppendUint32(b, uint32(n))
			}
			mu.Lock()
			defer mu.Unlock()
			w.Write(b)
			w.Write(head)
			w.Write(body)
			http.NewResponseController(w).Flush()
		}()
	}
	all.Wait()
}
