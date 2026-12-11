package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/joernott/eyas/eyaml"
	"github.com/rs/zerolog/log"
)

// ErrorMessage describes a failed request.
type ErrorMessage struct {
	ID      string `json:"id"`
	Message string `json:"message"`
	Err     string `json:"error,omitempty"`
}

// Response is the envelope of every API response.
type Response struct {
	Error *ErrorMessage `json:"error"`
	Data  any           `json:"data"`
}

// VersionInfo is returned by GET /api/version.
type VersionInfo struct {
	Version string `json:"version"`
}

func writeJSON(w http.ResponseWriter, code int, resp Response) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		log.Error().Err(err).Str("id", "ERR00006").Msg("Could not write response")
	}
}

func writeError(w http.ResponseWriter, code int, id string, message string, err error) {
	msg := &ErrorMessage{ID: id, Message: message}
	if err != nil {
		msg.Err = err.Error()
	}
	ev := log.Warn()
	if code >= 500 {
		ev = log.Error()
	}
	ev.Err(err).Str("id", id).Int("status", code).Msg(message)
	writeJSON(w, code, Response{Error: msg})
}

func (s *Server) handleKeys(w http.ResponseWriter, _ *http.Request) {
	names, err := s.keys.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "ERR00010", "Could not get key list", err)
		return
	}
	log.Debug().Strs("keys", names).Str("id", "DBG00001").Msg("Get PKCS7 keys")
	writeJSON(w, http.StatusOK, Response{Data: names})
}

func (s *Server) handleVersion(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, Response{Data: VersionInfo{Version: s.cfg.Version}})
}

// encryptRequest holds the fields common to all encryption forms.
type encryptRequest struct {
	output      eyaml.OutputType
	encryptors  map[string]*eyaml.Encryptor
	keyNamesLog []string
}

// parseCommon parses the form and the "output" and "use" fields. It writes
// the error response itself and returns false on failure.
func (s *Server) parseCommon(w http.ResponseWriter, r *http.Request, idPrefix string) (*encryptRequest, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxBodyBytes)
	if err := r.ParseForm(); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			writeError(w, http.StatusRequestEntityTooLarge, idPrefix+"0", "Request too large", err)
		} else {
			writeError(w, http.StatusBadRequest, idPrefix+"0", "Could not parse form data", err)
		}
		return nil, false
	}
	output, err := eyaml.ParseOutputType(r.PostForm.Get("output"))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, idPrefix+"1", "Illegal output format "+r.PostForm.Get("output"), err)
		return nil, false
	}
	use := r.PostForm["use"]
	if len(use) == 0 {
		writeError(w, http.StatusUnprocessableEntity, idPrefix+"2", "No PKCS7 key selected", nil)
		return nil, false
	}
	req := &encryptRequest{output: output, encryptors: map[string]*eyaml.Encryptor{}}
	for _, name := range use {
		enc, err := s.keys.Encryptor(name)
		if errors.Is(err, ErrUnknownKey) {
			writeError(w, http.StatusUnprocessableEntity, idPrefix+"3", "Unknown PKCS7 key "+name, nil)
			return nil, false
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, idPrefix+"4", "Could not load PKCS7 key "+name, err)
			return nil, false
		}
		req.encryptors[name] = enc
		req.keyNamesLog = append(req.keyNamesLog, name)
	}
	return req, true
}

func (s *Server) handleEncryptSingle(w http.ResponseWriter, r *http.Request) {
	req, ok := s.parseCommon(w, r, "ERR0002")
	if !ok {
		return
	}
	key := strings.TrimSpace(r.PostForm.Get("key"))
	if key == "" {
		writeError(w, http.StatusUnprocessableEntity, "ERR00025", "No key provided", nil)
		return
	}
	password := r.PostForm.Get("password1")
	if password == "" {
		writeError(w, http.StatusUnprocessableEntity, "ERR00026", "No password provided", nil)
		return
	}
	if _, present := r.PostForm["password2"]; present && r.PostForm.Get("password2") != password {
		writeError(w, http.StatusUnprocessableEntity, "ERR00027", "Passwords do not match", nil)
		return
	}
	data := map[string]string{}
	for name, enc := range req.encryptors {
		token, err := enc.Encrypt(password)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "ERR00028", "Could not encrypt with key "+name, err)
			return
		}
		data[name] = eyaml.Format(key, token, req.output) + "\n"
	}
	log.Info().Str("id", "INF00020").Strs("pkcs7", req.keyNamesLog).Str("key", key).Str("type", "single").Msg("Encrypted")
	writeJSON(w, http.StatusOK, Response{Data: data})
}

func (s *Server) handleEncryptYAML(w http.ResponseWriter, r *http.Request) {
	req, ok := s.parseCommon(w, r, "ERR0003")
	if !ok {
		return
	}
	input := r.PostForm.Get("yaml")
	if strings.TrimSpace(input) == "" {
		writeError(w, http.StatusUnprocessableEntity, "ERR00035", "No yaml data provided", nil)
		return
	}
	if err := eyaml.ValidateYAML(input); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "ERR00036", "Could not parse yaml data", err)
		return
	}
	data := map[string]string{}
	var stats eyaml.YAMLStats
	for name, enc := range req.encryptors {
		out, st, err := eyaml.EncryptYAML(input, enc, req.output)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "ERR00037", "Could not encrypt with key "+name, err)
			return
		}
		data[name] = out
		stats = st
	}
	log.Info().Str("id", "INF00030").Strs("pkcs7", req.keyNamesLog).Int("encrypted", stats.Encrypted).
		Int("skipped", stats.Skipped).Str("type", "yaml").Msg("Encrypted")
	writeJSON(w, http.StatusOK, Response{Data: data})
}

func (s *Server) handleEncryptCSV(w http.ResponseWriter, r *http.Request) {
	req, ok := s.parseCommon(w, r, "ERR0004")
	if !ok {
		return
	}
	keycol, err := strconv.Atoi(strings.TrimSpace(r.PostForm.Get("keycol")))
	if err != nil || keycol < 0 {
		writeError(w, http.StatusUnprocessableEntity, "ERR00045", "Key column must be a number >= 0", err)
		return
	}
	passcol, err := strconv.Atoi(strings.TrimSpace(r.PostForm.Get("passcol")))
	if err != nil || passcol < 0 {
		writeError(w, http.StatusUnprocessableEntity, "ERR00046", "Password column must be a number >= 0", err)
		return
	}
	sep, err := eyaml.ParseSeparator(r.PostForm.Get("separator"))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "ERR00047", "Illegal separator", err)
		return
	}
	header := r.PostForm.Get("header")
	entries, err := eyaml.ParseCSV(r.PostForm.Get("csv"), eyaml.CSVOptions{
		KeyColumn:      keycol,
		PasswordColumn: passcol,
		Separator:      sep,
		SkipHeader:     header == "on" || header == "true" || header == "1",
	})
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "ERR00048", "Could not parse csv data", err)
		return
	}
	data := map[string]string{}
	for name, enc := range req.encryptors {
		out, err := eyaml.EncryptEntries(entries, enc, req.output)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "ERR00049", "Could not encrypt with key "+name, err)
			return
		}
		data[name] = out
	}
	log.Info().Str("id", "INF00040").Strs("pkcs7", req.keyNamesLog).Int("entries", len(entries)).
		Str("type", "csv").Msg("Encrypted")
	writeJSON(w, http.StatusOK, Response{Data: data})
}
