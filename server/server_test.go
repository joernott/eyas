package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/joernott/eyas/internal/testkeys"
	"go.yaml.in/yaml/v3"
)

type fixture struct {
	srv  *Server
	h    http.Handler
	keys map[string]*testkeys.KeyPair
	dir  string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	keys := map[string]*testkeys.KeyPair{"prod": testkeys.New(t), "test": testkeys.New(t)}
	for name, kp := range keys {
		kp.WriteKeyDir(t, dir, name)
	}
	// directories that must not show up as keys
	if err := os.MkdirAll(filepath.Join(dir, "nokey"), 0o755); err != nil {
		t.Fatal(err)
	}
	keys["prod"].WriteKeyDir(t, dir, ".hidden")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	static := fstest.MapFS{
		"index.html":   {Data: []byte("<html>eyas</html>")},
		"css/eyas.css": {Data: []byte("body{}")},
	}
	srv, err := New(Config{KeyDir: dir, Version: "1.2.3", MaxBodyBytes: 64 << 10}, static)
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{srv: srv, h: srv.Handler(), keys: keys, dir: dir}
}

func (f *fixture) do(t *testing.T, method, path string, form url.Values) (*http.Response, Response, map[string]string) {
	t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req := httptest.NewRequest(method, path, body)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	res := rec.Result()
	var resp Response
	var data map[string]string
	if strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") {
		raw := struct {
			Error *ErrorMessage   `json:"error"`
			Data  json.RawMessage `json:"data"`
		}{}
		if err := json.NewDecoder(rec.Body).Decode(&raw); err != nil {
			t.Fatalf("invalid json response: %v", err)
		}
		resp.Error = raw.Error
		resp.Data = raw.Data
		_ = json.Unmarshal(raw.Data, &data)
	}
	return res, resp, data
}

func TestNewErrors(t *testing.T) {
	if _, err := New(Config{KeyDir: filepath.Join(t.TempDir(), "missing")}, fstest.MapFS{}); err == nil {
		t.Error("missing key dir: expected error")
	}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := New(Config{KeyDir: file}, fstest.MapFS{}); err == nil {
		t.Error("key dir is a file: expected error")
	}
}

func TestKeys(t *testing.T) {
	f := newFixture(t)
	res, resp, _ := f.do(t, "GET", "/api/keys", nil)
	if res.StatusCode != 200 || resp.Error != nil {
		t.Fatalf("status %d, error %+v", res.StatusCode, resp.Error)
	}
	var names []string
	if err := json.Unmarshal(resp.Data.(json.RawMessage), &names); err != nil {
		t.Fatal(err)
	}
	if strings.Join(names, ",") != "prod,test" {
		t.Errorf("keys = %v", names)
	}
	if res.Header.Get("Cache-Control") != "no-store" {
		t.Error("API responses must not be cached")
	}
}

func TestKeysEmptyDir(t *testing.T) {
	srv, err := New(Config{KeyDir: t.TempDir()}, fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/api/keys", nil))
	if got := strings.TrimSpace(rec.Body.String()); got != `{"error":null,"data":[]}` {
		t.Errorf("got %s", got)
	}
}

func TestKeysDirRemoved(t *testing.T) {
	f := newFixture(t)
	if err := os.RemoveAll(f.dir); err != nil {
		t.Fatal(err)
	}
	res, resp, _ := f.do(t, "GET", "/api/keys", nil)
	if res.StatusCode != 500 || resp.Error == nil || resp.Error.ID != "ERR00010" {
		t.Errorf("status %d, error %+v", res.StatusCode, resp.Error)
	}
}

func TestKeyStoreRejectsTraversal(t *testing.T) {
	f := newFixture(t)
	for _, name := range []string{"", ".", "..", "../prod", "prod/..", ".hidden", "nokey", "missing", `..\prod`, "/etc"} {
		if _, err := f.srv.keys.Encryptor(name); !errors.Is(err, ErrUnknownKey) {
			t.Errorf("Encryptor(%q): expected ErrUnknownKey, got %v", name, err)
		}
	}
	if err := os.WriteFile(filepath.Join(f.dir, "test", PublicKeyFile), []byte("garbage"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := f.srv.keys.Encryptor("test"); err == nil || errors.Is(err, ErrUnknownKey) {
		t.Errorf("broken key: expected load error, got %v", err)
	}
}

func TestVersionAndHealth(t *testing.T) {
	f := newFixture(t)
	_, resp, _ := f.do(t, "GET", "/api/version", nil)
	if string(resp.Data.(json.RawMessage)) != `{"version":"1.2.3"}` {
		t.Errorf("version = %s", resp.Data)
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, httptest.NewRequest("GET", "/healthz", nil))
	if rec.Code != 200 || rec.Body.String() != "ok\n" {
		t.Errorf("healthz: %d %q", rec.Code, rec.Body.String())
	}
}

func TestStaticAndHeaders(t *testing.T) {
	f := newFixture(t)
	for path, want := range map[string]string{"/": "<html>eyas</html>", "/css/eyas.css": "body{}"} {
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != 200 || rec.Body.String() != want {
			t.Errorf("%s: %d %q", path, rec.Code, rec.Body.String())
		}
		h := rec.Result().Header
		if !strings.Contains(h.Get("Content-Security-Policy"), "default-src 'self'") ||
			h.Get("X-Content-Type-Options") != "nosniff" || h.Get("X-Frame-Options") != "DENY" {
			t.Errorf("%s: security headers missing: %v", path, h)
		}
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, httptest.NewRequest("GET", "/missing.js", nil))
	if rec.Code != 404 {
		t.Errorf("missing file: %d", rec.Code)
	}
}

func TestUnknownAPI(t *testing.T) {
	f := newFixture(t)
	for _, tc := range []struct{ method, path string }{{"GET", "/api/nothing"}, {"GET", "/api/encrypt/single"}, {"POST", "/api/keys"}} {
		res, resp, _ := f.do(t, tc.method, tc.path, nil)
		if res.StatusCode != 404 && res.StatusCode != 405 {
			t.Errorf("%s %s: status %d", tc.method, tc.path, res.StatusCode)
		}
		if res.StatusCode == 404 && (resp.Error == nil || resp.Error.ID != "ERR00005") {
			t.Errorf("%s %s: expected JSON error, got %+v", tc.method, tc.path, resp.Error)
		}
	}
}

func TestEncryptSingle(t *testing.T) {
	f := newFixture(t)
	for _, output := range []string{"block", "string"} {
		form := url.Values{"key": {"my::password"}, "password1": {"s3cret"}, "password2": {"s3cret"},
			"output": {output}, "use": {"prod", "test"}}
		res, resp, data := f.do(t, "POST", "/api/encrypt/single", form)
		if res.StatusCode != 200 || resp.Error != nil {
			t.Fatalf("status %d, error %+v", res.StatusCode, resp.Error)
		}
		if len(data) != 2 {
			t.Fatalf("expected results for 2 keys, got %v", data)
		}
		for name, out := range data {
			prefix := map[string]string{"block": "my::password: >\n  ENC[PKCS7,", "string": "my::password: ENC[PKCS7,"}[output]
			if !strings.HasPrefix(out, prefix) {
				t.Errorf("%s/%s: unexpected output %q", output, name, out)
			}
			var tree map[string]string
			if err := yaml.Unmarshal([]byte(out), &tree); err != nil {
				t.Fatalf("output is not yaml: %v", err)
			}
			if got := f.keys[name].Decrypt(t, tree["my::password"]); got != "s3cret" {
				t.Errorf("%s: decrypted %q", name, got)
			}
		}
	}
}

func TestEncryptSingleWithoutRepeat(t *testing.T) {
	f := newFixture(t)
	form := url.Values{"key": {"k"}, "password1": {"p"}, "output": {"string"}, "use": {"prod"}}
	if res, resp, _ := f.do(t, "POST", "/api/encrypt/single", form); res.StatusCode != 200 {
		t.Errorf("status %d, error %+v", res.StatusCode, resp.Error)
	}
}

func TestEncryptValidation(t *testing.T) {
	f := newFixture(t)
	valid := url.Values{"key": {"k"}, "password1": {"p"}, "password2": {"p"}, "output": {"block"}, "use": {"prod"}}
	with := func(base url.Values, k, v string) url.Values {
		c := url.Values{}
		for key, val := range base {
			c[key] = val
		}
		if v == "<del>" {
			delete(c, k)
		} else {
			c.Set(k, v)
		}
		return c
	}
	csv := url.Values{"csv": {"a,b"}, "keycol": {"0"}, "passcol": {"1"}, "separator": {","}, "output": {"block"}, "use": {"prod"}}
	tests := []struct {
		name   string
		path   string
		form   url.Values
		status int
		id     string
	}{
		{"bad output", "/api/encrypt/single", with(valid, "output", "examples"), 422, "ERR00021"},
		{"no key selected", "/api/encrypt/single", with(valid, "use", "<del>"), 422, "ERR00022"},
		{"unknown key", "/api/encrypt/single", with(valid, "use", "../prod"), 422, "ERR00023"},
		{"no hiera key", "/api/encrypt/single", with(valid, "key", " "), 422, "ERR00025"},
		{"no password", "/api/encrypt/single", with(with(valid, "password1", ""), "password2", ""), 422, "ERR00026"},
		{"mismatch", "/api/encrypt/single", with(valid, "password2", "other"), 422, "ERR00027"},
		{"no yaml", "/api/encrypt/yaml", url.Values{"output": {"block"}, "use": {"prod"}}, 422, "ERR00035"},
		{"invalid yaml", "/api/encrypt/yaml", url.Values{"yaml": {"a: [b"}, "output": {"block"}, "use": {"prod"}}, 422, "ERR00036"},
		{"bad keycol", "/api/encrypt/csv", with(csv, "keycol", "x"), 422, "ERR00045"},
		{"negative passcol", "/api/encrypt/csv", with(csv, "passcol", "-1"), 422, "ERR00046"},
		{"bad separator", "/api/encrypt/csv", with(csv, "separator", ";;"), 422, "ERR00047"},
		{"column out of range", "/api/encrypt/csv", with(csv, "passcol", "5"), 422, "ERR00048"},
		{"no csv", "/api/encrypt/csv", with(csv, "csv", ""), 422, "ERR00048"},
		{"too large", "/api/encrypt/yaml", url.Values{"yaml": {strings.Repeat("a", 70<<10)}}, 413, "ERR00030"},
	}
	for _, tt := range tests {
		res, resp, _ := f.do(t, "POST", tt.path, tt.form)
		if res.StatusCode != tt.status || resp.Error == nil || resp.Error.ID != tt.id {
			t.Errorf("%s: status %d, error %+v; want %d %s", tt.name, res.StatusCode, resp.Error, tt.status, tt.id)
		}
	}
}

func TestEncryptBrokenKey(t *testing.T) {
	f := newFixture(t)
	if err := os.WriteFile(filepath.Join(f.dir, "test", PublicKeyFile), []byte("garbage"), 0o644); err != nil {
		t.Fatal(err)
	}
	form := url.Values{"key": {"k"}, "password1": {"p"}, "output": {"block"}, "use": {"test"}}
	res, resp, _ := f.do(t, "POST", "/api/encrypt/single", form)
	if res.StatusCode != 500 || resp.Error == nil || resp.Error.ID != "ERR00024" || resp.Error.Err == "" {
		t.Errorf("status %d, error %+v", res.StatusCode, resp.Error)
	}
}

func TestEncryptYAMLEndpoint(t *testing.T) {
	f := newFixture(t)
	input := "---\nlookup_options: {}\na::password: secret\na::list:\n  - one\n  - 2\na::flag: false\n"
	form := url.Values{"yaml": {input}, "output": {"block"}, "use": {"prod", "test"}}
	res, resp, data := f.do(t, "POST", "/api/encrypt/yaml", form)
	if res.StatusCode != 200 || resp.Error != nil {
		t.Fatalf("status %d, error %+v", res.StatusCode, resp.Error)
	}
	for name, out := range data {
		var tree struct {
			Password string   `yaml:"a::password"`
			List     []string `yaml:"a::list"`
			Flag     bool     `yaml:"a::flag"`
		}
		if err := yaml.Unmarshal([]byte(out), &tree); err != nil {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
		kp := f.keys[name]
		if kp.Decrypt(t, tree.Password) != "secret" || kp.Decrypt(t, tree.List[0]) != "one" ||
			kp.Decrypt(t, tree.List[1]) != "2" || tree.Flag {
			t.Errorf("%s: unexpected output\n%s", name, out)
		}
		if !strings.HasPrefix(out, "---\n") || !strings.Contains(out, "lookup_options: {}") {
			t.Errorf("%s: document structure lost\n%s", name, out)
		}
	}
}

func TestEncryptCSVEndpoint(t *testing.T) {
	f := newFixture(t)
	form := url.Values{"csv": {"name;key;pass\nx;a::one;\"p;1\"\r\ny;a::two;p2\r\n"}, "keycol": {"1"}, "passcol": {"2"},
		"separator": {";"}, "header": {"on"}, "output": {"string"}, "use": {"test"}}
	res, resp, data := f.do(t, "POST", "/api/encrypt/csv", form)
	if res.StatusCode != 200 || resp.Error != nil {
		t.Fatalf("status %d, error %+v", res.StatusCode, resp.Error)
	}
	var tree map[string]string
	if err := yaml.Unmarshal([]byte(data["test"]), &tree); err != nil {
		t.Fatal(err)
	}
	kp := f.keys["test"]
	if len(tree) != 2 || kp.Decrypt(t, tree["a::one"]) != "p;1" || kp.Decrypt(t, tree["a::two"]) != "p2" {
		t.Errorf("unexpected output %q", data["test"])
	}
}

func TestRun(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()

	f := newFixture(t)
	f.srv.cfg.Listen = addr
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- f.srv.Run(ctx) }()

	var res *http.Response
	for i := 0; i < 50; i++ {
		if res, err = http.Get("http://" + addr + "/healthz"); err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Errorf("status %d", res.StatusCode)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run returned %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("server did not shut down")
	}
}

func TestRunTLSMissingCert(t *testing.T) {
	f := newFixture(t)
	f.srv.cfg.Listen = "127.0.0.1:0"
	f.srv.cfg.TLS = true
	f.srv.cfg.CertFile = filepath.Join(f.dir, "missing.crt")
	f.srv.cfg.KeyFile = filepath.Join(f.dir, "missing.key")
	if err := f.srv.Run(context.Background()); err == nil {
		t.Error("expected error for missing certificate")
	}
}
