package web

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

func TestIndexReferencesExist(t *testing.T) {
	index, err := FS.ReadFile("index.html")
	if err != nil {
		t.Fatal(err)
	}
	refs := regexp.MustCompile(`(?:src|href)="([^"#:]+)"`).FindAllStringSubmatch(string(index), -1)
	if len(refs) < 3 {
		t.Fatalf("found only %d local references", len(refs))
	}
	for _, m := range refs {
		if _, err := fs.Stat(FS, strings.TrimPrefix(m[1], "/")); err != nil {
			t.Errorf("index.html references missing file %s", m[1])
		}
	}
}

// The Content-Security-Policy of the server forbids inline scripts and styles.
func TestIndexHasNoInlineCode(t *testing.T) {
	index, err := FS.ReadFile("index.html")
	if err != nil {
		t.Fatal(err)
	}
	html := string(index)
	if regexp.MustCompile(`<script(?:\s[^>]*)?>[^<]*\S[^<]*</script>`).MatchString(html) {
		t.Error("index.html contains an inline script")
	}
	for _, bad := range []string{" style=", "<style", " onclick=", " onload=", "javascript:"} {
		if strings.Contains(html, bad) {
			t.Errorf("index.html contains %q", bad)
		}
	}
}

func TestAudioFilesComplete(t *testing.T) {
	for _, sound := range []string{"ready", "alert", "red_alert", "tactinput_acknowledge", "tactinput_alt_acknowledge", "tactinput_neg_acknowledge"} {
		for _, ext := range []string{"ogg", "webm", "m4a"} {
			if _, err := fs.Stat(FS, "audio/"+sound+"."+ext); err != nil {
				t.Errorf("missing audio/%s.%s", sound, ext)
			}
		}
	}
}
