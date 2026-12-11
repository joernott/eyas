package cmd

import (
	"bytes"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/spf13/viper"
)

func TestParseLogLevel(t *testing.T) {
	for in, want := range map[string]zerolog.Level{
		"trace": zerolog.TraceLevel, "DEBUG": zerolog.DebugLevel, " info ": zerolog.InfoLevel,
		"warn": zerolog.WarnLevel, "error": zerolog.ErrorLevel, "fatal": zerolog.FatalLevel, "panic": zerolog.PanicLevel,
	} {
		got, err := parseLogLevel(in)
		if err != nil || got != want {
			t.Errorf("parseLogLevel(%q) = %v, %v", in, got, err)
		}
	}
	if _, err := parseLogLevel("verbose"); err == nil {
		t.Error("expected error for illegal level")
	}
}

func TestInitLoggingFile(t *testing.T) {
	defer func(l zerolog.Logger, lvl zerolog.Level) { log.Logger = l; zerolog.SetGlobalLevel(lvl) }(log.Logger, zerolog.GlobalLevel())
	file := filepath.Join(t.TempDir(), "eyas.log")
	closeLog, err := initLogging(file, "info")
	if err != nil {
		t.Fatal(err)
	}
	log.Info().Msg("hello")
	log.Debug().Msg("hidden")
	// close before reading/cleanup: Windows can't remove open files
	if err := closeLog(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"message":"hello"`) || strings.Contains(string(data), "hidden") {
		t.Errorf("unexpected log content %q", data)
	}
	if _, err := initLogging(filepath.Join(t.TempDir(), "missing", "x.log"), "info"); err == nil {
		t.Error("expected error for unwritable log file")
	}
	if _, err := initLogging("", "nonsense"); err == nil {
		t.Error("expected error for illegal level")
	}
}

func TestEnvironmentOverridesDefaults(t *testing.T) {
	t.Setenv("EYAS_PORT", "8080")
	t.Setenv("EYAS_SSL", "false")
	t.Setenv("EYAS_KEYDIR", "/keys")
	initConfig()
	if viper.GetInt("port") != 8080 || viper.GetBool("ssl") || viper.GetString("keydir") != "/keys" {
		t.Errorf("port=%d ssl=%v keydir=%q", viper.GetInt("port"), viper.GetBool("ssl"), viper.GetString("keydir"))
	}
}

func TestConfigFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "eyas.yaml")
	if err := os.WriteFile(file, []byte("port: 9443\nloglevel: debug\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	defer func(old string) { cfgFile = old }(cfgFile)
	cfgFile = file
	initConfig()
	if viper.GetInt("port") != 9443 || viper.GetString("loglevel") != "debug" {
		t.Errorf("config file not applied: port=%d loglevel=%s", viper.GetInt("port"), viper.GetString("loglevel"))
	}
}

func TestHealthURL(t *testing.T) {
	for _, tt := range []struct {
		ssl  bool
		bind string
		port int
		want string
	}{
		{false, "", 8080, "http://127.0.0.1:8080/healthz"},
		{true, "0.0.0.0", 8443, "https://127.0.0.1:8443/healthz"},
		{true, "::", 8443, "https://127.0.0.1:8443/healthz"},
		{false, "::1", 80, "http://[::1]:80/healthz"},
		{false, "eyas.example.com", 80, "http://eyas.example.com:80/healthz"},
	} {
		if got := healthURL(tt.ssl, tt.bind, tt.port); got != tt.want {
			t.Errorf("healthURL(%v, %q, %d) = %s, want %s", tt.ssl, tt.bind, tt.port, got, tt.want)
		}
	}
}

func TestHealthcheckCommand(t *testing.T) {
	healthy := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" || !healthy {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer srv.Close()
	host, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	t.Setenv("EYAS_SSL", "false")
	t.Setenv("EYAS_BIND", host)
	t.Setenv("EYAS_PORT", port)
	rootCmd.SetArgs([]string{"healthcheck"})
	defer rootCmd.SetArgs(nil)
	if err := Execute(); err != nil {
		t.Errorf("healthy server: %v", err)
	}
	healthy = false
	if err := Execute(); err == nil {
		t.Error("unhealthy server: expected error")
	}
	srv.Close()
	if err := Execute(); err == nil {
		t.Error("stopped server: expected error")
	}
}

func TestVersionCommand(t *testing.T) {
	var out bytes.Buffer
	rootCmd.SetOut(&out)
	rootCmd.SetArgs([]string{"version"})
	defer rootCmd.SetArgs(nil)
	if err := Execute(); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != Version {
		t.Errorf("version output %q", out.String())
	}
}
