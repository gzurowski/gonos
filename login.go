package main

import (
	"bytes"
	_ "embed"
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

// handleLoginPage answers GET /login, the page that Sonos opens to link an account.
func (s *server) handleLoginPage(w http.ResponseWriter, _ *http.Request) {
	var buf bytes.Buffer
	if err := loginTemplate.Execute(&buf, nil); err != nil {
		slog.Error("render login page", "err", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", loginCSP)
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	w.Write(buf.Bytes())
}
