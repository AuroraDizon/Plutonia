package main

// Bibles on disk, in Plutonia's own data folder:
//   bibles/<id>/bible.json          its name, cover, folders, and which folders are private
//   bibles/<id>/pages/<item>.json   one page, or the card of one picture, PDF, ebook or other file
//   bibles/<id>/history/<item>/     older versions of a page
//   bibles/<id>/base/<item>.json    what this device last had in common with the home server
//   files/<sum>.<ext>               pictures, PDFs and so on, named after what's in them, so each is there once
//   view/<sum>.webp, <sum>-t.webp   smaller pictures made from large ones
// Beside them settings.json and sync.json. Files are always replaced whole.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Shelf struct {
	dir string
	mu  sync.Mutex // writing history
}

var (
	goodID   = regexp.MustCompile(`^[A-Za-z0-9-]{1,40}$`)
	goodPath = regexp.MustCompile(`^(settings\.json|sync\.json|[A-Za-z0-9-]{1,40}/(bible\.json|(pages|base)/[A-Za-z0-9-]{1,40}\.json))$`)
	goodFile = regexp.MustCompile(`^[0-9a-f]{32}\.[a-z0-9]{1,5}$`)
	goodView = regexp.MustCompile(`^[0-9a-f]{32}(-t)?\.webp$`)
)

// kinds says what may be kept, and as what. Nothing here is a program.
var kinds = map[string]string{"png": "picture", "jpg": "picture", "jpeg": "picture", "webp": "picture", "gif": "picture", "bmp": "picture", "avif": "picture", "svg": "picture",
	"pdf": "pdf", "epub": "book",
	"txt": "doc", "rtf": "doc", "csv": "doc", "doc": "doc", "docx": "doc", "odt": "doc", "xls": "doc", "xlsx": "doc", "ods": "doc", "ppt": "doc", "pptx": "doc", "odp": "doc",
	"mobi": "doc", "azw3": "doc", "cbz": "doc", "cbr": "doc", "mp3": "sound", "m4a": "sound", "wav": "sound", "ogg": "sound", "flac": "sound", "mp4": "doc", "webm": "doc", "mov": "doc"}

func extOf(name string) string {
	return strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
}

// Item is a page or the card of a file. The page knows more fields than these; only the importer writes from here.
type Item struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Folder  string `json:"folder"`
	Text    string `json:"text,omitempty"`
	File    string `json:"file,omitempty"`
	Ext     string `json:"ext,omitempty"`
	Size    int64  `json:"size,omitempty"`
	From    string `json:"from,omitempty"` // where in the vault it came from
	Seed    string `json:"seed,omitempty"` // the sum of what was brought in, to see later which side changed
	Made    int64  `json:"made"`
	Changed int64  `json:"changed"`
	Gone    int64  `json:"gone,omitempty"`
}

func (s *Shelf) bibles() string { return filepath.Join(s.dir, "bibles") }

func (s *Shelf) path(name string) string {
	if !goodPath.MatchString(name) {
		return ""
	}
	if !strings.Contains(name, "/") {
		return filepath.Join(s.dir, name)
	}
	return filepath.Join(s.bibles(), filepath.FromSlash(name))
}

func (s *Shelf) list() []string {
	out := []string{}
	es, _ := os.ReadDir(s.bibles())
	for _, e := range es {
		if _, err := os.Stat(filepath.Join(s.bibles(), e.Name(), "bible.json")); err == nil && goodID.MatchString(e.Name()) {
			out = append(out, e.Name())
		}
	}
	return out
}

// folder sends every file of one kind as one answer: {"item": {...}, ...}. One that can't be read is null.
func (s *Shelf) folder(id, kind string, w io.Writer) error {
	dir := filepath.Join(s.bibles(), id, kind)
	es, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	sep := "{"
	for _, e := range es {
		p, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || !goodID.MatchString(p) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil || !json.Valid(b) {
			b = []byte("null")
		}
		fmt.Fprintf(w, "%s%q:", sep, p)
		w.Write(b)
		sep = ","
	}
	if sep == "{" {
		io.WriteString(w, "{")
	}
	_, err = io.WriteString(w, "}")
	return err
}

// keepOld puts the version of a page that is about to be replaced aside, at most one every ten minutes.
func (s *Shelf) keepOld(name string) {
	id, rest, _ := strings.Cut(name, "/")
	page, ok := strings.CutPrefix(rest, "pages/")
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := os.ReadFile(s.path(name))
	if err != nil {
		return
	}
	var i Item
	if json.Unmarshal(b, &i) != nil || i.Kind != "page" || strings.TrimSpace(i.Text) == "" {
		return
	}
	dir := filepath.Join(s.bibles(), id, "history", strings.TrimSuffix(page, ".json"))
	old := versions(dir)
	now := time.Now().UnixMilli()
	if len(old) > 0 && now-old[len(old)-1] < 10*60*1000 {
		return
	}
	if os.MkdirAll(dir, 0o700) != nil || os.WriteFile(filepath.Join(dir, strconv.FormatInt(now, 10)+".json"), b, 0o600) != nil {
		return
	}
	for ; len(old) >= 60; old = old[1:] {
		os.Remove(filepath.Join(dir, strconv.FormatInt(old[0], 10)+".json"))
	}
}

func versions(dir string) (out []int64) {
	es, _ := os.ReadDir(dir)
	for _, e := range es {
		if n, err := strconv.ParseInt(strings.TrimSuffix(e.Name(), ".json"), 10, 64); err == nil {
			out = append(out, n)
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a] < out[b] })
	return
}

// take keeps a file under the sum of what's in it. want is that sum when it's known already, or "".
func (s *Shelf) take(r io.Reader, ext, want string) (sum string, size int64, err error) {
	if kinds[ext] == "" {
		return "", 0, errors.New("Plutonia Archive can't keep files of this kind.")
	}
	dir := filepath.Join(s.dir, "files")
	if err = os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	f, err := os.CreateTemp(dir, "new-*.tmp")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	h := sha256.New()
	size, err = io.Copy(io.MultiWriter(f, h), r)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return
	}
	sum = hex.EncodeToString(h.Sum(nil))[:32]
	if want != "" && want != sum {
		return "", 0, errors.New("the file didn't arrive whole")
	}
	to := filepath.Join(dir, sum+"."+ext)
	if i, e := os.Stat(to); e == nil && i.Size() == size {
		return
	}
	for i := 0; i < 8; i++ {
		if err = os.Rename(f.Name(), to); err == nil {
			return
		}
		time.Sleep(60 * time.Millisecond)
	}
	return
}

func (s *Shelf) file(name string) string {
	if !goodFile.MatchString(name) {
		return ""
	}
	return filepath.Join(s.dir, "files", name)
}

// write puts a whole file in place at once, so a power cut leaves either the old one or the new one.
func write(name string, r io.Reader, size int64) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(name), "new-*.tmp")
	if err != nil {
		return err
	}
	n, err := io.Copy(f, r)
	if err == nil && size >= 0 && n != size {
		err = errors.New("the file didn't arrive whole")
	}
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	for i := 0; err == nil; i++ { // a virus scanner may hold the old one for a moment
		if err = os.Rename(f.Name(), name); err == nil {
			return nil
		} else if i < 8 {
			time.Sleep(60 * time.Millisecond)
			err = nil
		}
	}
	os.Remove(f.Name())
	return err
}

var badName = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]+`)
var reserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com\d|lpt\d)(\.|$)`)

func fileName(s, instead string) string {
	s = strings.Trim(strings.Join(strings.Fields(badName.ReplaceAllString(s, " ")), " "), " .")
	if r := []rune(s); len(r) > 90 {
		s = strings.Trim(string(r[:90]), " .")
	}
	if s == "" {
		return instead
	}
	if reserved.MatchString(s) {
		s = "_" + s
	}
	return s
}

// spot finds a name in a folder that nothing has yet.
func spot(dir, base, ext string) string {
	for i := 1; ; i++ {
		n := base
		if i > 1 {
			n = fmt.Sprintf("%s (%d)", base, i)
		}
		if p := filepath.Join(dir, n+ext); !exists(p) {
			return p
		}
	}
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

func copyTo(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	return write(to, in, -1)
}

// export writes a whole bible as ordinary files: a .md file for each page, and everything else as it came in.
// It always makes a new folder, so nothing there is ever written over.
func (s *Shelf) export(id, docs string) (string, error) {
	var b struct {
		Name    string   `json:"name"`
		Folders []string `json:"folders"`
	}
	raw, err := os.ReadFile(filepath.Join(s.bibles(), id, "bible.json"))
	if err != nil {
		return "", err
	}
	if err := json.Unmarshal(raw, &b); err != nil {
		return "", err
	}
	top := spot(docs, fileName(b.Name, "Bible")+" "+time.Now().Format("2006-01-02"), "")
	at := func(folder string) string {
		p := top
		for _, x := range strings.Split(folder, "/") {
			if x != "" {
				p = filepath.Join(p, fileName(x, "_"))
			}
		}
		return p
	}
	if err := os.MkdirAll(top, 0o755); err != nil {
		return "", err
	}
	for _, f := range b.Folders {
		os.MkdirAll(at(f), 0o755)
	}
	fs, _ := filepath.Glob(filepath.Join(s.bibles(), id, "pages", "*.json"))
	missing := 0
	for _, f := range fs {
		raw, err := os.ReadFile(f)
		var i Item
		if err != nil || json.Unmarshal(raw, &i) != nil {
			missing++
			continue
		}
		if i.Gone != 0 {
			continue
		}
		dir := at(i.Folder)
		if i.Kind == "page" {
			err = write(spot(dir, fileName(i.Title, "Untitled"), ".md"), strings.NewReader(i.Text), -1)
		} else {
			err = copyTo(s.file(i.File+"."+i.Ext), spot(dir, strings.TrimSuffix(fileName(i.Title, "File"), "."+i.Ext), "."+i.Ext))
		}
		if os.IsNotExist(err) {
			missing++
		} else if err != nil {
			return top, err
		}
	}
	if missing > 0 {
		return top, fmt.Errorf("%d things aren't on this device yet, so they aren't in the copy", missing)
	}
	return top, nil
}
