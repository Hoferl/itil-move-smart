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

## Stand

Sprint 1 (Suche, Beobachten, Verspätungs-/Ausfall-Pop-ups) und Sprint 2
(Tabs, barrierefreie Verbindungen, Aufzugsstörungen, Alternativen,
Benachrichtigungsregeln) sind umgesetzt, dazu die Kanban-Tasks „Verkehrsanbieter“,
„Pop-up schließt nach 10 s“ und „Automatische Neusuche“. Sprint 4: S4-US08-T01
(Test-Login-Daten, `POST /api/login`), T02 (Login-UI, `requireLogin`) und
S4-US09-T01 (Favoriten) sind umgesetzt; offen ist US07 (exploratives Testen). Anforderungen: `PROTOTYP_REQUIREMENTS.md`
bzw. `SPRINT2_REQUIREMENTS.md` (liegen nicht im Repo, nur beim Team).

## Struktur

```
main.go           Server-Start, Routing (Go-1.22-Muster "GET /pfad"), embed
data.go           Datenmodell, Orte, Anbieter, Routenvarianten (pair/train, Bus automatisch), Generierung
search.go         /api/stops, /api/connections, toJSON (API-Darstellung einer Verbindung)
events.go         Verspätungen/Ausfälle, SSE-Broker (publish(name, v)), Admin-Endpunkte
elevators.go      Aufzugsstörungen je Ort (voreingestellt: St. Pölten Hbf), Admin-Endpunkte
alternatives.go   /api/alternatives (5 Regeln, siehe Kommentar an findAlternatives)
users.go          Test-Login: feste Demo-Zugänge (users), checkLogin, POST /api/login
operators_test.go Tests für operatorFor und die Anbieter in Daten und API
*_test.go         Unit-Tests (httptest für Handler und SSE)
static/
  index.html      Fahrgast-Ansicht: Tabs "Suche" / "Beobachtet"
  shared.js       $, el, fetchJSON, badge(), statusBadge(), operatorBadge(), connectionBadges() – auch für Admin
  app.js          Fahrgast-Logik: Suche, Beobachten, Pop-ups, Regeln, Alternativen, SSE
  style.css       gemeinsames Styling (auch Admin)
  admin.html      Demo-Seite: Verspätungen, Ausfälle, Aufzüge (Skript inline, nutzt shared.js)
```

## Wo steht was (Fachlogik)

- **Testdaten:** `pairs` in `data.go`. Je Ortspaar mind. eine barrierefreie und eine
  nicht barrierefreie Zugvariante; `pair()` ergänzt einen Bus (barrierefrei, +40 %).
  Via-Orte sind **Stop-IDs** und nur Orte aus `stops` (sonst greifen Aufzugsstörungen nicht).
  `TestDataConsistency` prüft das.
- **Takt / IDs:** r1 alle 30 min ab :00, r2/r3 stündlich ab :15/:30, Bus ab :40.
  ID: `<von>_<nach>_<r1|r2|r3|bus>_<HHMM>`.
- **Verkehrsanbieter:** Typ `Operator` (ID, Name, Kürzel) und Map `operators` in
  `data.go`. Jede `Connection` hat `OperatorID`, gesetzt beim Generieren über
  `operatorFor(mode, stopIDs)`: Zug → `oebb`; Bus mit St. Pölten Hbf als Start, Ziel
  oder Via → `mrb` (Mostviertel Regionalbus, ausgedacht); sonstiger Bus → `postbus`.
  `Mode` (Zug/Bus) bleibt daneben bestehen. Die API liefert `operator: {id, name, short}`.
  Frontend: `operatorBadge()` zeigt „🚆 ÖBB“, „🚌 PB“, „🚌 MRB“ (title/aria-label mit
  vollem Namen); fehlt `operator` (alte localStorage-Einträge), wie früher „🚌 Bus“/„🚆 Zug“.
  **Neuer Anbieter:** eine Zeile in `operators` und eine Regel in `operatorFor`
  ergänzen, Fall in `TestOperatorFor` (operators_test.go) aufnehmen.
- **Aufzug betroffen:** irgendein Ort aus `Connection.StopIDs()` (Start, Via, Ziel).
- **Alternativen:** `findAlternatives` – gleiche Strecke, nicht selbst, Abfahrt
  0–90 min nach Plan, nicht ausgefallen/≤ 5 min verspätet, bei barrierefrei ohne
  Aufzugsstörung, sortiert nach tatsächlicher Ankunft, max. 2.
- **Benachrichtigungsregeln:** nur im Frontend, `shouldNotify(previous, next)` und
  `rememberedState()` in `app.js`. Gemerkt wird `lastNotified` je beobachteter
  Verbindung. Das Feld `notify` im SSE-Event (Go `shouldNotify`) ist nur die
  Grundregel aus Sprint 1 und wird vom Frontend nicht mehr verwendet.
- **Beobachtete Verbindung (localStorage):** API-Objekt der Verbindung plus
  `accessibleOnly` (Filter beim Beobachten) und `lastNotified`.
- **Badges:** immer über `connectionBadges()` / `statusBadge()` aus `shared.js`
  (Symbol `aria-hidden`, Text sichtbar). Keine eigenen Badge-Varianten bauen.
- **Pop-ups:** `showToast()` in `app.js`. Störungs-Pop-ups (Ausfall, Verspätung,
  Aufzug) schließen sich nach `POPUP_DURATION_MS` (10 s, einzige Stelle; geht als
  CSS-Variable `--popup-duration` an den Balken). Der Balken `.toast-timer` ist eine
  CSS-Animation und zugleich der Timer (`animationend` → `closeToast()`); bei Hover
  oder Fokus im Pop-up pausiert sie per CSS. `prefers-reduced-motion`: statischer
  Balken, Schließen trotzdem nach 10 s. Kurze Bestätigungen nutzen `autoHide`.
- **Suche:** `runSearch(q)` in `app.js` für Button und automatische Suche. Die
  automatische Suche ist erst aktiv, nachdem einmal per Button gesucht wurde
  (`hasSearched`), und bleibt dann aktiv. Automatisch gesucht wird bei Auswahl eines
  Vorschlags in Von/Nach, Fokusverlust mit geändertem Ort, „Tauschen“,
  Abfahrt/Ankunft und An-/Abhaken von „Nur barrierefreie“ (sofort) – nicht beim
  Zeitfeld –, nur mit zwei gültigen, verschiedenen Orten und nur bei geänderter
  Eingabe (`sameQuery`, `lastQuery`). Regel: **veraltete Ergebnisse nie anzeigen** – bei
  ungültiger Eingabe sofort `clearResults()` mit Hinweis, während der Suche sind die
  alten Ergebnisse ausgeblendet (Spinner), überholte Antworten verwirft `searchId`.
  Über der Liste steht, wofür sie gilt (`#results-heading`). Spinner mindestens
  `MIN_LOADING_MS` (400 ms, nur Frontend).
- **Test-Login (Sprint 4, S4-US08-T01):** `users` in `users.go` (Schlüssel =
  Benutzername klein, Passwort als nicht exportiertes Feld → nie im JSON).
  `POST /api/login` prüft nur die Daten: 200 `{username, name}`, 401 bei falschen
  Daten (eine Meldung für beide Fälle), 400 bei fehlenden Angaben/kaputtem JSON.
  Keine Sitzung auf dem Server; wer angemeldet ist, merkt sich das Frontend (T02).
- **Login im Frontend (S4-US08-T02):** Abschnitt „Test-Login“ in `app.js`.
  `currentUser` ({username, name} oder null) in localStorage unter
  `pendler-assistent.user`; Kopfzeile über `renderAccount()`, Dialog
  `#login-dialog` (`<dialog>`, `openLogin(reason, onSuccess)`). Änderungen über
  `setUser()`, das das DOM-Event `userchange` auslöst (auch bei Login in einem
  anderen Tab). Neue Funktionen, die Login brauchen: `requireLogin("Name", aktion)`
  – öffnet sonst den Dialog und führt die Aktion nach dem Login aus.
- **Favoriten (US09):** Abschnitt „Favoriten“ in `app.js`. Favorit =
  `{from, fromName, to, toName, accessible}` (ohne Uhrzeit), gleich wenn Start, Ziel
  und `accessible` gleich sind. Je Nutzer in localStorage unter
  `pendler-assistent.favorites.<username>`, max. `MAX_FAVORITES` (10). Speichern über
  `toggleFavorite()` → `requireLogin("Favoriten", …)`. `useFavorite()` füllt das
  Formular und ruft `runSearch()` (setzt `hasSearched`). Button-Zustand über
  `renderFavoriteButton()`, aufgerufen bei Auswahl/Ungültig in Von/Nach, Tauschen,
  Barrierefrei-Filter und `userchange`. Liste `#favorites` nur angemeldet sichtbar.
  **Suchen und Beobachten bleiben ohne Login** (US08), nur Zusatzfunktionen wie
  Favoriten (US09) sollen ihn verlangen. Nur Demo, kein Schutz für echten Betrieb.
- **Tabs:** `showTab()` in `app.js`, Zustand im URL-Hash (`#suche`, `#beobachtet`).

## Konventionen

- Zeiten intern als Minuten seit Mitternacht (`int`), nach außen `"HH:MM"`.
- Verbindungs-IDs, z. B. `wien-hbf_linz-hbf_r1_0730`, `wien-hbf_linz-hbf_bus_0740`.
  Tests und README verwenden konkrete IDs und Zeiten (v. a. Wien Hbf → Linz Hbf),
  also beim Ändern der Testdaten Tests und README-Demo mitprüfen.
- Tests setzen globalen Zustand zurück: `resetDisruptions()`, `resetElevators()`.
- Fehler der API: HTTP 400 (bzw. 404 beim Aufheben ohne Störung) mit `{"error": "..."}`.
- SSE: alle Events gehen an alle Clients; das Frontend entscheidet, was es betrifft.
  Neue Event-Typen: `events.publish("name", payload)` und im Frontend
  `source.addEventListener("name", …)` in `connectEvents()`.
- Beobachtete Verbindungen kennt nur der Browser (`localStorage`, Schlüssel
  `pendler-assistent.watched`, Zugriffe in `try/catch`).
- Frontend baut DOM mit `el(tag, class, text)` und `textContent` (kein `innerHTML`).
- Commit-Messages auf Deutsch, ein Commit pro Arbeitsschritt.

## Prüfen vor dem Abschluss

1. `gofmt -l .` leer, `go vet ./...`, `go test ./...` grün.
2. Server starten und Endpunkte mit curl prüfen (inkl. Fehlerfälle, siehe README).
3. SSE: `curl -N localhost:8080/api/events` offen lassen, Störung/Aufzug auslösen.
4. Im Browser (Geräteansicht) Demo-Ablauf aus der README durchspielen.

## Nicht umsetzen (außerhalb des Scopes)

Preise, Pünktlichkeitsstatistik, Favoriten mit festen Fahrzeiten (Favoriten ohne Uhrzeit gibt es), echtes Web Push,
Service Worker, echte Benutzerverwaltung (Registrierung, gehashte Passwörter,
Sitzungen; erlaubt ist nur der Demo-Login aus `users.go`), Datenbank, Deployment.