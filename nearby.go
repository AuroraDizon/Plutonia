package main

// What the other Solless apps on this PC keep, for a profile that friends may see and for notes made by
// speaking: Europa's played songs and videos, Pallas's notes. Only read, never changed (but for the
// switches <app>.on below), and nothing leaves this
// PC unless the person says so in Plutonia. Apps can also leave a file of their own for this:
//   %AppData%\Solless\activity\<app>.json   {"items":[{"kind":"watch|music|read|job","t":title,"by":...,"at":ms,"bad":true,"why":...}]}

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
)

type did struct {
	Kind string `json:"kind,omitempty"`
	T    string `json:"t"`
	By   string `json:"by,omitempty"`
	At   int64  `json:"at"`
	Bad  bool   `json:"bad,omitempty"`
	Why  string `json:"why,omitempty"`
}

var goodNote = regexp.MustCompile(`^[a-z0-9]{6,40}$`)

func apps() string {
	if t := os.Getenv("PLUTONIA_APPS"); t != "" {
		return t
	}
	c, _ := os.UserConfigDir()
	return c
}

func readJSON(v any, parts ...string) bool {
	b, err := os.ReadFile(filepath.Join(append([]string{apps()}, parts...)...))
	return err == nil && json.Unmarshal(b, v) == nil
}

func newest(l []did, n int) []did {
	sort.SliceStable(l, func(a, b int) bool { return l[a].At > l[b].At })
	out, seen := []did{}, map[string]bool{}
	for _, d := range l {
		if k := d.Kind + d.T + "\n" + d.By; d.T != "" && !seen[k] && len(out) < n {
			seen[k] = true
			out = append(out, d)
		}
	}
	return out
}

func nearby() map[string]any {
	music, watched, read := []did{}, []did{}, []did{}
	var plays []struct {
		ID string `json:"id"`
		At int64  `json:"at"`
	}
	if readJSON(&plays, "Europa", "played.json") && len(plays) > 0 {
		var lib struct {
			Tracks json.RawMessage `json:"tracks"`
		}
		type track struct {
			ID, T, A, AA string
		}
		readJSON(&lib, "Europa", "library.json")
		var list []track
		if json.Unmarshal(lib.Tracks, &list) != nil { // kept by path in some versions
			var m map[string]track
			json.Unmarshal(lib.Tracks, &m)
			for _, t := range m {
				list = append(list, t)
			}
		}
		names := map[string]track{}
		for _, t := range list {
			names[t.ID] = t
		}
		for _, p := range plays {
			if t, ok := names[p.ID]; ok {
				if t.A == "" {
					t.A = t.AA
				}
				music = append(music, did{T: t.T, By: t.A, At: p.At * 1000})
			}
		}
	}
	var videos struct {
		Videos []struct {
			T    string `json:"t"`
			By   string `json:"by"`
			Seen int64  `json:"seen"`
		} `json:"videos"`
	}
	readJSON(&videos, "Europa", "videos.json")
	for _, v := range videos.Videos {
		if v.Seen > 0 {
			if v.Seen < 1e11 { // seconds
				v.Seen *= 1000
			}
			watched = append(watched, did{T: v.T, By: v.By, At: v.Seen})
		}
	}
	logs := map[string][]did{}
	for _, app := range []string{"sol-light", "mercury", "jupitoria"} {
		var f struct {
			Items []did `json:"items"`
		}
		if !readJSON(&f, "Solless", "activity", app+".json") {
			continue
		}
		jobs := []did{}
		for _, d := range f.Items {
			switch d.Kind {
			case "watch":
				watched = append(watched, d)
			case "music":
				music = append(music, d)
			case "read":
				read = append(read, d)
			case "job":
				jobs = append(jobs, d)
			}
		}
		if len(jobs) > 0 {
			sort.SliceStable(jobs, func(a, b int) bool { return jobs[a].At > jobs[b].At })
			logs[app] = jobs[:min(len(jobs), 200)]
		}
	}
	return map[string]any{"music": newest(music, 20), "watched": newest(watched, 20), "read": newest(read, 20), "logs": logs, "pallas": pallas()}
}

type spoken struct {
	ID      string            `json:"id"`
	Title   string            `json:"title"`
	Text    string            `json:"text"`
	Created int64             `json:"created"`
	Changed int64             `json:"changed"`
	Names   map[string]string `json:"names,omitempty"`
}

func pallas() []spoken {
	out := []spoken{}
	fs, _ := filepath.Glob(filepath.Join(apps(), "Pallas", "notes", "*.json"))
	for _, f := range fs {
		var n spoken
		if b, err := os.ReadFile(f); err == nil && json.Unmarshal(b, &n) == nil && goodNote.MatchString(n.ID) {
			out = append(out, n)
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Created > out[b].Created })
	return out
}

func serveNearby(w http.ResponseWriter, r *http.Request) {
	if r.Method == "POST" { // a help log is only written while this file is there; switched off, what was written goes too
		var on map[string]bool
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&on); err != nil {
			fail(w, err)
			return
		}
		dir := filepath.Join(apps(), "Solless", "activity")
		for _, app := range []string{"mercury", "jupitoria"} {
			sign := filepath.Join(dir, app+".on")
			if on[app] {
				if err := os.MkdirAll(dir, 0o700); err != nil {
					fail(w, err)
					return
				}
				os.WriteFile(sign, nil, 0o600)
			} else if exists(sign) {
				os.Remove(sign)
				os.Remove(filepath.Join(dir, app+".json"))
			}
		}
	}
	reply(w, nearby())
}
