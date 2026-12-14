// Test-Login (Sprint 4, S4-US08-T01).
//
// NUR DEMO, nicht für den öffentlichen Betrieb: Die Zugänge stehen fest im
// Code, Passwörter im Klartext, es gibt keine Sitzung auf dem Server. Der
// Server prüft nur Benutzername und Passwort; wer angemeldet ist, merkt sich
// das Frontend. Suchen und Beobachten funktionieren weiterhin ohne Login (US08).
package main

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strings"
)

// User ist ein Testzugang. Das Passwort ist ein nicht exportiertes Feld und
// wird deshalb nie als JSON ausgeliefert.
type User struct {
	Username string `json:"username"`
	Name     string `json:"name"`
	password string
}

// users enthält die festen Testzugänge (Schlüssel: Benutzername, klein).
var users = map[string]User{
	"demo":    {Username: "demo", Name: "Demo-Fahrgast", password: "demo123"},
	"pendler": {Username: "pendler", Name: "Paula Pendlerin", password: "pendler123"},
}

// checkLogin liefert den Nutzer, wenn Benutzername und Passwort stimmen.
// Beim Benutzernamen zählen Groß-/Kleinschreibung und Leerzeichen am Rand nicht.
func checkLogin(username, password string) (User, bool) {
	u, ok := users[strings.ToLower(strings.TrimSpace(username))]
	if !ok {
		return User{}, false
	}
	if subtle.ConstantTimeCompare([]byte(u.password), []byte(password)) != 1 {
		return User{}, false
	}
	return u, true
}

// POST /api/login  Body: {"username": "...", "password": "..."}
func handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "ungültiges JSON")
		return
	}
	if strings.TrimSpace(req.Username) == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "Benutzername und Passwort angeben")
		return
	}
	u, ok := checkLogin(req.Username, req.Password)
	if !ok {
		// Gleiche Meldung für unbekannten Nutzer und falsches Passwort.
		writeError(w, http.StatusUnauthorized, "Benutzername oder Passwort falsch")
		return
	}
	writeJSON(w, http.StatusOK, u)
}
