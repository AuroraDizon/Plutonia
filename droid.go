//go:build android || droid

package main

// The Android app starts this program without a window (Engine.java) and shows its pages itself. The two write lines
// of JSON to each other: what the app has to do goes out, what it found out comes in.

import (
	"archive/zip"
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var out sync.Mutex

func tell(what string, v any) {
	b, _ := json.Marshal(map[string]any{what: v})
	out.Lock()
	defer out.Unlock()
	fmt.Println(string(b))
}

var names struct { // the servers where names are looked up
	sync.Mutex
	at []string
	n  int
}

func init() {
	// Android has no file that says where; it tells its apps, and the app tells this program
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		names.Lock()
		to := "1.1.1.1"
		if len(names.at) > 0 {
			to = names.at[names.n%len(names.at)]
			names.n++ // the next try asks the next one
		}
		names.Unlock()
		d := net.Dialer{Timeout: 5 * time.Second}
		return d.DialContext(ctx, network, net.JoinHostPort(to, "53"))
	}}
}

var picked = make(chan string)

// attached listens to the app until that ends.
func attached(a *App) {
	in := bufio.NewReader(os.Stdin)
	for {
		l, err := in.ReadBytes('\n')
		if err != nil {
			os.Exit(0)
		}
		var v struct {
			DNS    []string `json:"dns"`
			In     []string `json:"in"`
			Picked *string  `json:"picked"`
		}
		if json.Unmarshal(l, &v) != nil {
			continue
		}
		if v.DNS != nil {
			at := []string{}
			for _, s := range v.DNS {
				if !strings.Contains(s, "%") && net.ParseIP(s) != nil { // one with a % is only good beside its network's number
					at = append(at, s)
				}
			}
			names.Lock()
			names.at, names.n = at, 0
			names.Unlock()
		}
		if v.In != nil {
			a.addIncoming(v.In)
		}
		if v.Picked != nil {
			select {
			case picked <- *v.Picked:
			default: // nobody waits any more
			}
		}
	}
}

func pickFolder(string) string {
	tell("pick", true)
	select {
	case p := <-picked:
		return p
	case <-time.After(30 * time.Minute):
		return ""
	}
}

func openFile(p string) { tell("open", p) }

// showInFolder: the app asks where to save it. A folder goes as one zip.
func showInFolder(p string) {
	if i, err := os.Stat(p); err == nil && i.IsDir() {
		z := p + ".zip"
		if err := zipped(p, z); err != nil {
			fmt.Fprintln(os.Stderr, "zip:", err)
			os.Remove(z)
			return
		}
		os.RemoveAll(p)
		p = z
	}
	tell("save", p)
}

func zipped(dir, to string) error {
	f, err := os.Create(to)
	if err != nil {
		return err
	}
	z := zip.NewWriter(f)
	err = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		n, _ := filepath.Rel(filepath.Dir(dir), p)
		n = filepath.ToSlash(n)
		i, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() {
			_, err = z.Create(n + "/")
			return err
		}
		h := &zip.FileHeader{Name: n, Method: zip.Deflate, Modified: i.ModTime()}
		if !strings.HasSuffix(n, ".md") { // pictures and PDFs are small already
			h.Method = zip.Store
		}
		w, err := z.CreateHeader(h)
		if err != nil {
			return err
		}
		r, err := os.Open(p)
		if err != nil {
			return err
		}
		defer r.Close()
		_, err = io.Copy(w, r)
		return err
	})
	if e := z.Close(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	return err
}

func documents() string               { return os.TempDir() }
func openWindow(string, string) error { return nil }
func nameWindows()                    {}
func bringForward()                   {}
func showError(s string)              { fmt.Fprintln(os.Stderr, s) }
func browser() string                 { return "" }
func quiet(*exec.Cmd)                 {}
