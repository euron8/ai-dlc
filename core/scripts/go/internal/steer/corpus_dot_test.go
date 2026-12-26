package steer

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// A transcript whose name opens with a dot is read once another file has made its directory a corpus.
func TestADotTranscriptIsReadBesideAnother(t *testing.T) {
	w, _ := world(t)
	dir := corpus(t, map[string][]byte{
		".x.jsonl": jsonl(t, userText(1, "good morning")),
		"s.jsonl":  jsonl(t, userText(1, "good evening")),
	})
	if !HoldsTranscript(w, dir) {
		t.Fatal("a plain transcript beside a dot one is none")
	}
	o, err := Corpus{Dir: dir}.open(w, bound{})
	if err != nil || len(o.files) != 2 || filepath.Base(o.files[0]) != ".x.jsonl" {
		t.Errorf("the members: %v %v", o.files, err)
	}
}

// corpusShut is a file layer that reads or lists none of the paths it is given.
type corpusShut struct {
	base.FS
	shut string
}

func (f corpusShut) ReadFile(p string) ([]byte, error) {
	if p == f.shut {
		return nil, errors.New("shut")
	}
	return f.FS.ReadFile(p)
}

func (f corpusShut) ReadDir(p string) ([]string, error) {
	if p == f.shut {
		return nil, errors.New("shut")
	}
	return f.FS.ReadDir(p)
}

// An error made here names an odd path quoted, on one line.
func TestCorpusErrorsAreOneLine(t *testing.T) {
	w, _ := world(t)
	dir := t.TempDir() + "/odd\nname"
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := dir + "/s.jsonl"
	put(t, file, nil)
	open := w.FS
	for name, call := range map[string]func() error{
		"no transcript": func() error { _, err := Corpus{Transcript: dir + "/none"}.open(w, bound{}); return err },
		"no directory":  func() error { _, err := Corpus{Dir: dir + "/none"}.open(w, bound{}); return err },
		"not listed": func() error {
			w.FS = corpusShut{open, dir}
			_, err := Corpus{Dir: dir}.open(w, bound{})
			return err
		},
		"a session": func() error { _, err := SessionKind(w, dir+"/none"); return err },
		"not read": func() error {
			w.FS = corpusShut{open, file}
			rd := &reader{w: w, cache: map[string]*member{}, failed: map[string]error{}}
			_, err := rd.read(file)
			return err
		},
	} {
		w.FS = open
		err := call()
		if err == nil || strings.Contains(err.Error(), "\n") || !strings.Contains(err.Error(), `odd\nname`) {
			t.Errorf("%s: %q", name, err)
		}
	}
}
