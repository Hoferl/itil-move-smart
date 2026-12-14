package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheckLogin(t *testing.T) {
	cases := []struct {
		username, password string
		want               bool
	}{
		{"demo", "demo123", true},
		{"  DeMo ", "demo123", true}, // Groß-/Kleinschreibung und Leerzeichen egal
		{"pendler", "pendler123", true},
		{"demo", "DEMO123", false}, // Passwort beachtet Groß-/Kleinschreibung
		{"demo", "", false},
		{"demo", "pendler123", false},
		{"unbekannt", "demo123", false},
		{"", "", false},
	}
	for _, c := range cases {
		u, ok := checkLogin(c.username, c.password)
		if ok != c.want {
			t.Errorf("checkLogin(%q, %q) = %v, want %v", c.username, c.password, ok, c.want)
		}
		if ok && u.Username != strings.ToLower(strings.TrimSpace(c.username)) {
			t.Errorf("checkLogin(%q): falscher Nutzer %q", c.username, u.Username)
		}
	}
}

func TestTestUsersConsistent(t *testing.T) {
	if len(users) == 0 {
		t.Fatal("keine Testzugänge vorhanden")
	}
	for key, u := range users {
		if key != u.Username || key != strings.ToLower(key) {
			t.Errorf("Schlüssel %q passt nicht zu Benutzername %q (muss gleich und klein sein)", key, u.Username)
		}
		if u.Name == "" || u.password == "" {
			t.Errorf("Testzugang %q unvollständig", key)
		}
	}
}

func TestLoginAPI(t *testing.T) {
	srv := httptest.NewServer(newMux())
	defer srv.Close()

	// Erfolgreicher Login liefert Nutzer, aber nie das Passwort
	resp, err := http.Post(srv.URL+"/api/login", "application/json",
		strings.NewReader(`{"username": "Demo", "password": "demo123"}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Login: status %d, body %s", resp.StatusCode, raw)
	}
	if strings.Contains(strings.ToLower(string(raw)), "password") || strings.Contains(string(raw), "demo123") {
		t.Errorf("Antwort enthält das Passwort: %s", raw)
	}
	code, body := doRequest(t, "POST", srv.URL+"/api/login", `{"username": "demo", "password": "demo123"}`)
	if code != http.StatusOK || body["username"] != "demo" || body["name"] != "Demo-Fahrgast" {
		t.Errorf("Login: %d %v", code, body)
	}

	// Falsche Daten: 401, gleiche Meldung für unbekannten Nutzer und falsches Passwort
	_, wrongPw := doRequest(t, "POST", srv.URL+"/api/login", `{"username": "demo", "password": "falsch"}`)
	code, unknown := doRequest(t, "POST", srv.URL+"/api/login", `{"username": "niemand", "password": "demo123"}`)
	if code != http.StatusUnauthorized {
		t.Errorf("unbekannter Nutzer: status %d, want 401", code)
	}
	if wrongPw["error"] == nil || wrongPw["error"] != unknown["error"] {
		t.Errorf("Meldungen unterscheiden sich: %v / %v", wrongPw, unknown)
	}
	if code, _ := doRequest(t, "POST", srv.URL+"/api/login", `{"username": "demo", "password": "falsch"}`); code != http.StatusUnauthorized {
		t.Errorf("falsches Passwort: status %d, want 401", code)
	}

	// Fehlende Angaben und kaputtes JSON: 400
	for _, b := range []string{`{}`, `{"username": "demo"}`, `{"username": "  ", "password": "x"}`, `kein json`} {
		if code, body := doRequest(t, "POST", srv.URL+"/api/login", b); code != http.StatusBadRequest || body["error"] == nil {
			t.Errorf("POST %s: %d %v, want 400 mit error", b, code, body)
		}
	}

	// Nur POST meldet an (GET landet beim Datei-Server und liefert 404)
	resp, err = http.Get(srv.URL + "/api/login?username=demo&password=demo123")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		t.Errorf("GET /api/login darf nicht anmelden, status %d", resp.StatusCode)
	}
}
