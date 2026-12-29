package main

// Bringing in an Obsidian vault, or any folder of .md files. The vault is only read, never changed.
// Notes become pages, everything else is copied. Each thing remembers where it came from, so bringing the
// same vault in again only adds what's new and refreshes pages that weren't changed here since.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type vault struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// vaults are the ones Obsidian itself has open or remembers.
func vaults() []vault {
	out := []vault{}
	at := os.Getenv("PLUTONIA_OBSIDIAN")
	if at == "" {
		c, err := os.UserConfigDir()
		if err != nil {
			return out
		}
		at = filepath.Join(c, "obsidian", "obsidian.json")
	}
	b, err := os.ReadFile(at)
	var j struct {
		Vaults map[string]struct {
			Path string `json:"path"`
			TS   int64  `json:"ts"`
		} `json:"vaults"`
	}
	if err != nil || json.Unmarshal(b, &j) != nil {
		return out
	}
	when := map[string]int64{}
	for _, v := range j.Vaults {
		if i, err := os.Stat(v.Path); err == nil && i.IsDir() {
			out = append(out, vault{filepath.Base(v.Path), v.Path})
			when[v.Path] = v.TS
		}
	}
	sort.Slice(out, func(a, b int) bool { return when[out[a].Path] > when[out[b].Path] })
	return out
}

type vaultFile struct {
	rel  string // with /
	size int64
	mod  time.Time
}

func junk(name string) bool {
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "~") || strings.HasSuffix(strings.ToLower(name), ".tmp")
}

func walkVault(root string) (files []vaultFile, dirs []string, err error) {
	if i, e := os.Stat(root); e != nil || !i.IsDir() {
		return nil, nil, errors.New("That folder can't be opened.")
	}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return nil // one folder that can't be read doesn't stop the rest
		}
		if p == root {
			return nil
		}
		if junk(d.Name()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			dirs = append(dirs, rel)
			return nil
		}
		if i, e := d.Info(); e == nil && i.Mode().IsRegular() {
			files = append(files, vaultFile{rel, i.Size(), i.ModTime()})
		}
		return nil
	})
	return
}

func isNote(rel string) bool {
	e := extOf(rel)
	return e == "md" || e == "markdown"
}

type part struct {
	Path  string `json:"path"` // "" for what lies loose in the vault itself
	Notes int    `json:"notes"`
	Pics  int    `json:"pics"`
	PDFs  int    `json:"pdfs"`
	Other int    `json:"other"`
	Bytes int64  `json:"bytes"`
}

// lookAt counts what is in each of the vault's top folders.
func lookAt(root string) (any, error) {
	files, dirs, err := walkVault(root)
	if err != nil {
		return nil, err
	}
	parts := map[string]*part{"": {}}
	for _, d := range dirs {
		if !strings.Contains(d, "/") {
			parts[d] = &part{Path: d}
		}
	}
	for _, f := range files {
		top, _, deep := strings.Cut(f.rel, "/")
		if !deep {
			top = ""
		}
		p := parts[top]
		if p == nil {
			continue
		}
		switch k := kinds[extOf(f.rel)]; {
		case isNote(f.rel):
			p.Notes++
		case k == "picture":
			p.Pics++
		case k == "pdf":
			p.PDFs++
		case k != "":
			p.Other++
		default:
			continue
		}
		p.Bytes += f.size
	}
	out := []*part{}
	for _, p := range parts {
		if p.Path != "" || p.Notes+p.Pics+p.PDFs+p.Other > 0 {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(a, b int) bool { return strings.ToLower(out[a].Path) < strings.ToLower(out[b].Path) })
	return map[string]any{"name": filepath.Base(root), "path": root, "parts": out}, nil
}

// Bringing is how far it is.
type Bringing struct {
	Bible   string   `json:"bible"`
	Running bool     `json:"running"`
	Done    int      `json:"done"`
	Total   int      `json:"total"`
	New     int      `json:"new"`
	Fresh   int      `json:"fresh"`   // pages the vault had a newer version of
	Same    int      `json:"same"`    // there already
	Kept    []string `json:"kept"`    // changed on both sides: Plutonia's was left alone
	Skipped []string `json:"skipped"` // kinds it can't keep
	Bad     []string `json:"bad"`
	Error   string   `json:"error,omitempty"`
}

type importer struct {
	mu sync.Mutex
	b  Bringing
}

func (m *importer) state() Bringing {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.b
	c.Kept, c.Skipped, c.Bad = append([]string{}, c.Kept...), append([]string{}, c.Skipped...), append([]string{}, c.Bad...)
	return c
}

var embeds = regexp.MustCompile(`!\[\[([^\]|#]+)[^\]]*\]\]|!\[[^\]]*\]\(<?([^)>]+)>?\)`)

// text reads a note, also an old one that isn't in UTF-8.
func text(b []byte) string {
	b = []byte(strings.TrimPrefix(string(b), "\ufeff"))
	if !utf8.Valid(b) {
		const high = "€\u0081‚ƒ„…†‡ˆ‰Š‹Œ\u008dŽ\u008f\u0090‘’“”•–—˜™š›œ\u009džŸ"
		r, w := []rune(high), strings.Builder{}
		for _, c := range b {
			if c >= 0x80 && c < 0xa0 {
				w.WriteRune(r[c-0x80])
			} else {
				w.WriteRune(rune(c))
			}
		}
		b = []byte(w.String())
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

func seedOf(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:16]) }

func (m *importer) start(s *Shelf, root, bible string, want []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.b.Running {
		return errors.New("Something is being brought in already.")
	}
	if !goodID.MatchString(bible) || !exists(filepath.Join(s.bibles(), bible, "bible.json")) {
		return errors.New("That bible isn't there.")
	}
	m.b = Bringing{Bible: bible, Running: true}
	go func() {
		err := m.bring(s, root, bible, want)
		m.mu.Lock()
		m.b.Running = false
		if err != nil {
			m.b.Error = err.Error()
		}
		m.mu.Unlock()
	}()
	return nil
}

func (m *importer) bring(s *Shelf, root, bible string, want []string) error {
	files, dirs, err := walkVault(root)
	if err != nil {
		return err
	}
	in := func(rel string) bool {
		for _, w := range want {
			if w == "" && !strings.Contains(rel, "/") || w != "" && (rel == w || strings.HasPrefix(rel, w+"/")) {
				return true
			}
		}
		return false
	}
	// one folder alone: what's in it becomes the top of the bible
	strip := ""
	if len(want) == 1 && want[0] != "" {
		strip = want[0] + "/"
	}
	folderOf := func(rel string) string {
		d := path.Dir(strings.TrimPrefix(rel, strip))
		if d == "." {
			return ""
		}
		return d
	}
	byName, byPath := map[string][]int{}, map[string]int{}
	for i, f := range files {
		n := strings.ToLower(path.Base(f.rel))
		byName[n] = append(byName[n], i)
		byPath[strings.ToLower(f.rel)] = i
	}
	take, texts := map[int]bool{}, map[int]string{}
	for i, f := range files {
		if !in(f.rel) {
			continue
		}
		take[i] = true
		if !isNote(f.rel) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f.rel)))
		if err != nil {
			m.mu.Lock()
			m.b.Bad = append(m.b.Bad, f.rel)
			m.mu.Unlock()
			delete(take, i)
			continue
		}
		texts[i] = text(b)
		// the pictures on it come along, wherever in the vault they are
		for _, e := range embeds.FindAllStringSubmatch(texts[i], -1) {
			t := strings.TrimSpace(e[1])
			if t == "" {
				t, _ = url.PathUnescape(strings.TrimSpace(e[2]))
			}
			t = strings.ToLower(strings.TrimPrefix(t, "/"))
			for _, p := range []string{t, path.Join(strings.ToLower(path.Dir(f.rel)), t)} {
				if j, ok := byPath[p]; ok && !isNote(files[j].rel) {
					take[j] = true
				}
			}
			for _, j := range byName[path.Base(t)] {
				if !isNote(files[j].rel) {
					take[j] = true
				}
			}
		}
	}
	// what came from this vault before
	had := map[string]map[string]json.RawMessage{}
	pages := filepath.Join(s.bibles(), bible, "pages")
	es, _ := os.ReadDir(pages)
	for _, e := range es {
		b, err := os.ReadFile(filepath.Join(pages, e.Name()))
		var raw map[string]json.RawMessage
		var i Item
		if err == nil && json.Unmarshal(b, &raw) == nil && json.Unmarshal(b, &i) == nil && i.From != "" {
			had[i.From] = raw
		}
	}
	order := []int{}
	for i := range take {
		order = append(order, i)
	}
	// pages first, then small files before large ones
	sort.Slice(order, func(a, b int) bool {
		x, y := files[order[a]], files[order[b]]
		if isNote(x.rel) != isNote(y.rel) {
			return isNote(x.rel)
		}
		return x.size < y.size || x.size == y.size && x.rel < y.rel
	})
	m.mu.Lock()
	m.b.Total = len(order)
	m.mu.Unlock()
	name := filepath.Base(root)
	one := func(f vaultFile, i int) (what string, err error) {
		from, now := name+"/"+f.rel, time.Now().UnixMilli()
		it := Item{ID: newID(8), Folder: folderOf(f.rel), From: from, Made: f.mod.UnixMilli(), Changed: now}
		if isNote(f.rel) {
			it.Kind, it.Title, it.Text = "page", strings.TrimSuffix(path.Base(f.rel), path.Ext(f.rel)), texts[i]
			it.Seed = seedOf(it.Text)
		} else {
			it.Ext = extOf(f.rel)
			if it.Kind = kinds[it.Ext]; it.Kind == "" {
				return "skipped", nil
			}
			it.Title = path.Base(f.rel)
		}
		old := had[from]
		if old != nil && it.Kind == "page" {
			var o Item
			b, _ := json.Marshal(old)
			json.Unmarshal(b, &o)
			if o.Seed == it.Seed || o.Gone != 0 { // nothing new there, or thrown away here
				return "same", nil
			}
			if seedOf(o.Text) != o.Seed {
				if o.Text == it.Text {
					return "same", nil
				}
				return "kept", nil
			}
			// only the words are the vault's: a new place, title or picture given here stays
			for k, v := range map[string]any{"text": it.Text, "seed": it.Seed, "changed": now} {
				old[k], _ = json.Marshal(v)
			}
			s.keepOld(bible + "/pages/" + o.ID + ".json")
			b, _ = json.Marshal(old)
			return "fresh", write(filepath.Join(pages, o.ID+".json"), strings.NewReader(string(b)), -1)
		}
		if it.Kind != "page" {
			r, err := os.Open(filepath.Join(root, filepath.FromSlash(f.rel)))
			if err != nil {
				return "", err
			}
			it.File, it.Size, err = s.take(r, it.Ext, "")
			r.Close()
			if err != nil {
				return "", err
			}
			if old != nil {
				var o Item
				b, _ := json.Marshal(old)
				json.Unmarshal(b, &o)
				if o.File == it.File || o.Gone != 0 {
					return "same", nil
				}
				for k, v := range map[string]any{"file": it.File, "size": it.Size, "changed": now} {
					old[k], _ = json.Marshal(v)
				}
				b, _ = json.Marshal(old)
				return "fresh", write(filepath.Join(pages, o.ID+".json"), strings.NewReader(string(b)), -1)
			}
		}
		b, _ := json.Marshal(it)
		return "new", write(filepath.Join(pages, it.ID+".json"), strings.NewReader(string(b)), -1)
	}
	for _, i := range order {
		f := files[i]
		what, err := one(f, i)
		m.mu.Lock()
		m.b.Done++
		switch {
		case err != nil:
			m.b.Bad = append(m.b.Bad, f.rel)
		case what == "new":
			m.b.New++
		case what == "fresh":
			m.b.Fresh++
		case what == "same":
			m.b.Same++
		case what == "kept":
			m.b.Kept = append(m.b.Kept, f.rel)
		case what == "skipped":
			m.b.Skipped = append(m.b.Skipped, f.rel)
		}
		bad := len(m.b.Bad)
		m.mu.Unlock()
		if err != nil && bad > 50 {
			return err // most likely a full disk
		}
	}
	// folders, also the empty ones
	at := filepath.Join(s.bibles(), bible, "bible.json")
	raw, err := os.ReadFile(at)
	if err != nil {
		return err
	}
	var b map[string]any
	if err := json.Unmarshal(raw, &b); err != nil {
		return err
	}
	all := map[string]bool{}
	if l, ok := b["folders"].([]any); ok {
		for _, x := range l {
			if t, ok := x.(string); ok {
				all[t] = true
			}
		}
	}
	for _, d := range dirs {
		if in(d) && d != strings.TrimSuffix(strip, "/") {
			all[strings.TrimPrefix(d, strip)] = true
		}
	}
	list := []string{}
	for f := range all {
		list = append(list, f)
	}
	sort.Strings(list)
	b["folders"], b["changed"] = list, time.Now().UnixMilli()
	out, _ := json.Marshal(b)
	return write(at, strings.NewReader(string(out)), -1)
}
