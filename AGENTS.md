# AGENTS.md – Hinweise für Änderungen am Projekt

Kurzreferenz für alle, die (auch als KI-Agent) an diesem Projekt weiterarbeiten.
Ausführliche Nutzung und Demo: siehe `README.md`.

## Projekt

MoveSmart (Repo: `pendler-assistent`): Click-Dummy eines Pendler-Assistenten für
ein Uni-Projekt (Scrum-Übung). Wird nur lokal im Desktop-Browser gezeigt
(Handyansicht über die DevTools). Keine echten Verkehrsdaten, kein Deployment.

## Harte Regeln

- **Backend:** Go (go.mod: `go 1.25`), **nur Standardbibliothek**, keine Abhängigkeiten.
- **Frontend:** reines HTML/CSS/Vanilla JS, **kein Build-Schritt, kein npm**.
  Dateien werden per `embed` aus `static/` ausgeliefert.
- Daten liegen **im Speicher** (hardcodiert bzw. beim Start generiert), keine DB, keine Dateien.
- Veränderlicher Zustand (Störungen, SSE-Clients) immer mit Mutex absichern.
- Oberfläche **auf Deutsch**, mobile-first (max. ~430 px Breite).
- Einfach und lesbar vor vollständig: es ist ein Prototyp.
- Bestehenden Code erweitern, nicht neu schreiben.

## Befehle

```bash
go run .              # Server auf http://localhost:8080 (Admin: /admin)
go build ./...
go vet ./...
gofmt -l .            # muss leer sein
go test ./...
```

Ist lokal nur eine ältere Go-Version ohne Netz für den Toolchain-Download
vorhanden, kann man mit einer temporären go.mod außerhalb des Repos testen:
`GOTOOLCHAIN=local GOFLAGS=-modfile=/tmp/go.mod go test ./...` (die echte
go.mod nicht ändern, keine Features neuer als die installierte Version nutzen).

## Struktur

```
main.go         Server-Start, Routing (Go-1.22-Muster "GET /pfad"), embed
data.go         Datenmodell, Orte, Routenvarianten, Generierung der Abfahrten
search.go       /api/stops, /api/connections, JSON-Darstellung einer Verbindung
events.go       Störungen, SSE-Broker, Admin-Endpunkte für Störungen
*_test.go       Unit-Tests (httptest für Handler und SSE)
static/
  index.html    Fahrgast-Ansicht
  app.js        Logik der Fahrgast-Ansicht
  style.css     gemeinsames Styling (auch Admin)
  admin.html    Demo-Seite zum Auslösen von Störungen (Skript inline)
```

## Konventionen

- Zeiten intern als Minuten seit Mitternacht (`int`), nach außen `"HH:MM"`.
- Verbindungs-IDs: `<von>_<nach>_r<Variante>_<HHMM>`, z. B. `wien-hbf_linz-hbf_r1_0730`.
  Tests und README verwenden diese ID, also beim Ändern der Testdaten stabil halten.
- Fehler der API: HTTP 400 (bzw. 404 beim Aufheben ohne Störung) mit `{"error": "..."}`.
- SSE: alle Events gehen an alle Clients; das Frontend entscheidet, was es betrifft.
- Beobachtete Verbindungen kennt nur der Browser (`localStorage`, Schlüssel
  `pendler-assistent.watched`, Zugriffe in `try/catch`).
- Frontend baut DOM mit `el(tag, class, text)` und `textContent` (kein `innerHTML`).
- Commit-Messages auf Deutsch, ein Commit pro Arbeitsschritt.

## Nicht umsetzen (außerhalb des Scopes)

Preise, Pünktlichkeitsstatistik, Favoriten mit festen Fahrzeiten, echtes Web Push,
Service Worker, Login, Datenbank, Deployment.
