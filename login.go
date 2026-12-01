package main

import (
	"bytes"
	_ "embed"
	"errors"
	"html/template"
	"log/slog"
	"net/http"
)

// loginCSP lets the login page load nothing but its inline styles,
// post its form only to itself, and forbid being framed by any other page.
const loginCSP = "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'"

//go:embed login.html
var loginHTML string

// loginTemplate is parsed at startup, so that a broken template is found before the first request.
var loginTemplate = template.Must(template.New("login").Parse(loginHTML))

// loginPage is the data for loginTemplate.
type loginPage struct {
	Message string
	Done    bool
}

// handleLoginPage answers GET /login, the page that Sonos opens to link an account.
func (s *server) handleLoginPage(w http.ResponseWriter, _ *http.Request) {
	writeLoginPage(w, http.StatusOK, loginPage{})
}

// handleLogin answers POST /login.
// It queries the Subsonic server to check whether the login is valid.
func (s *server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	user, password := r.PostForm.Get("username"), r.PostForm.Get("password")
	if user == "" || password == "" {
		writeLoginPage(w, http.StatusBadRequest, loginPage{Message: "Enter your username and password."})
		return
	}

	err := s.subsonic.ping(r.Context(), newCredentials(user, password))
	if e, ok := errors.AsType[*subsonicError](err); ok && e.Code == codeWrongCredentials {
		slog.Info("login rejected", "err", err)
		writeLoginPage(w, http.StatusForbidden, loginPage{Message: "Login failed. Check your username and password."})
		return
	}
	if err != nil {
		slog.Warn("login check failed", "err", err)
		writeLoginPage(w, http.StatusBadGateway, loginPage{Message: "Failed to check login with the Subsonic server."})
		return
	}
	writeLoginPage(w, http.StatusOK, loginPage{Message: "Login successful.", Done: true})
}

// writeLoginPage sends the login page with the given status.
func writeLoginPage(w http.ResponseWriter, status int, page loginPage) {
	var buf bytes.Buffer
	if err := loginTemplate.Execute(&buf, page); err != nil {
		slog.Error("render login page", "err", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", loginCSP)
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(status)
	w.Write(buf.Bytes())
}
