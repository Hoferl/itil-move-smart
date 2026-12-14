# MoveSmart – Pendler-Assistent (Prototyp, Sprint 1 bis 4)

Click-Dummy für das Uni-Projekt. Fahrgäste suchen Verbindungen, auf Wunsch nur
barrierefreie. Beobachtete Verbindungen melden Verspätungen, Ausfälle und
ausgefallene Aufzüge live, jeweils mit einer passenden Alternative.
Es gibt keine echten Verkehrsdaten, alles liegt im Speicher.

- Backend: Go 1.25, nur Standardbibliothek
- Frontend: HTML, CSS, Vanilla JavaScript (kein Build-Schritt)

## Starten

```bash
go run .
```

| Seite            | URL                          |
|------------------|------------------------------|
| Fahrgast-Ansicht | http://localhost:8080/       |
| Admin (Demo)     | http://localhost:8080/admin  |

Tests und Prüfungen:

```bash
gofmt -l .     # keine Ausgabe = formatiert
go vet ./...
go test ./...
```

## Demo-Ablauf

Vorbereitung: `go run .` starten und in Chrome die **Fahrgast-Ansicht** öffnen,
mit DevTools → Geräteansicht (z. B. iPhone 14). In einem zweiten Tab **/admin**
öffnen. Beim Start ist der Aufzug in **St. Pölten Hbf** bereits außer Betrieb.

1. **Barrierefrei suchen:** Von *Wien Hbf* nach *Linz Hbf*, Uhrzeit 07:10,
   **Nur barrierefreie Verbindungen** anhaken und suchen. Alle Treffer tragen
   das Badge ♿ Barrierefrei, darunter auch ein Bus (🚌 PB). Zum Vergleich ohne Haken
   suchen: Dann erscheint auch die nicht barrierefreie Verbindung 07:30 über
   St. Pölten, mit ⚠ Aufzug außer Betrieb: St. Pölten Hbf.
2. **Beobachten:** Mit Haken bei **07:15 → 08:40 (über Wien Meidling)** auf
   **Beobachten** tippen und Benachrichtigungen erlauben. Es erscheint nur ein
   kurzer Toast, der Tab wechselt nicht. Der Tab zeigt **Beobachtet (1)**.
3. **Aufzug fällt aus:** In der Admin-Seite unter **Aufzüge** bei *Wien
   Meidling* auf **Ausfall** klicken. Die Fahrgast-Ansicht zeigt sofort ein
   Pop-up „Aufzug in Wien Meidling außer Betrieb – betrifft Ihre Verbindung …“
   mit einer **barrierefreien Alternative** (07:30 → 08:45, ♿). Dazu kommt eine
   Systembenachrichtigung. **Ansehen** wechselt in den Tab „Beobachtet“ mit
   rotem Punkt, Markierung „Barrierefrei beobachtet“ und Block „Alternative“.
4. **Eskalation:** Admin oben Wien Hbf → Linz Hbf, 07:10, **Verbindungen
   laden**, 07:15 wählen:
   - **+10 min** → Pop-up mit Alternative
   - nochmal **+10 min** → kein Pop-up
   - **+20 min** → „Verspätung erhöht sich …“
   - **Ausfall** → rotes Pop-up
   - **Störung aufheben** → kurzer Toast „Störung aufgehoben“
   - danach **+10 min** → wieder ein Pop-up
5. Aufräumen: Aufzug Wien Meidling **Repariert** (Badge verschwindet ohne Pop-up).

## Regeln für Benachrichtigungen

Die Regeln gelten nur für beobachtete Verbindungen und stehen in
`static/app.js` in `shouldNotify(previous, next)`. `previous` ist dabei der
zuletzt gemeldete Zustand.

| Vorher gemeldet | Neues Event | Benachrichtigung? |
|---|---|---|
| nichts / ok | Verspätung ≤ 5 min | nein (nur Badge) |
| nichts / ok | Verspätung > 5 min | ja |
| Verspätung X min | Verspätung ≥ X + 5 min | ja („Verspätung erhöht sich …“) |
| Verspätung X min | geringer oder gleich | nein |
| nicht Ausfall | Ausfall | ja, immer (rotes Pop-up) |
| Ausfall | erneut Ausfall | nein |
| beliebig | aufgehoben | kein Pop-up, nur Toast „Störung aufgehoben“, Zustand zurückgesetzt |

Wird die Lage ohne Meldung besser (z. B. Ausfall → +10 min), merkt sich das
Frontend den besseren Zustand. Eine erneute Verschlechterung meldet sich dann
wieder.

**Aufzüge:** Fällt ein Aufzug an einem Ort einer beobachteten Verbindung aus
(Start, Umstieg oder Ziel), gibt es immer ein Pop-up. Eine Alternative enthält
es nur, wenn die Verbindung **barrierefrei beobachtet** wird. Eine Reparatur
entfernt nur das Badge.

**Alternativen:** Es gibt höchstens 2 Alternativen auf derselben Strecke. Sie
fahren 0–90 min nach der planmäßigen Abfahrt ab, sind nicht ausgefallen und
höchstens 5 min verspätet. Sortiert wird nach tatsächlicher Ankunft. Bei
barrierefrei beobachteten Verbindungen kommen nur barrierefreie Alternativen
ohne Aufzugsstörung in Frage.

## Per curl

```bash
# Suche (optional nur barrierefrei)
curl 'localhost:8080/api/connections?from=wien-hbf&to=linz-hbf&time=07:10&mode=departure&accessible=true'

# Alternativen
curl 'localhost:8080/api/alternatives?connectionId=wien-hbf_linz-hbf_r2_0715&accessible=true'

# Verspätung / Ausfall / Aufheben
curl -X POST localhost:8080/admin/disruption \
  -d '{"connectionId": "wien-hbf_linz-hbf_r1_0730", "type": "delay", "delayMinutes": 10}'
curl -X POST localhost:8080/admin/disruption \
  -d '{"connectionId": "wien-hbf_linz-hbf_r1_0730", "type": "cancel"}'
curl -X DELETE localhost:8080/admin/disruption/wien-hbf_linz-hbf_r1_0730

# Aufzug außer Betrieb / repariert / Liste
curl -X POST localhost:8080/admin/elevator-outage -d '{"stopId": "wien-meidling"}'
curl -X DELETE localhost:8080/admin/elevator-outage/wien-meidling
curl localhost:8080/admin/elevator-outages

# Live-Events mitlesen (disruption und elevator)
curl -N localhost:8080/api/events

# Test-Login (nur Demo-Zugänge)
curl -X POST localhost:8080/api/login -d '{"username": "demo", "password": "demo123"}'
```

Verbindungs-IDs haben die Form `<von>_<nach>_<variante>_<HHMM>`. Die Variante
ist `r1`, `r2`, `r3` (Zug) oder `bus`, z. B. `wien-hbf_linz-hbf_bus_0740`. Die
IDs stehen auch in der Antwort von `/api/connections`.

## API

| Methode | Pfad | Zweck |
|---|---|---|
| GET | `/api/stops?q=<text>` | Autovervollständigung der Orte |
| GET | `/api/connections?from=<id>&to=<id>&time=HH:MM&mode=departure\|arrival[&accessible=true]` | 5 Verbindungen ab bzw. bis zur Zeit |
| GET | `/api/alternatives?connectionId=<id>&accessible=true\|false` | bis zu 2 Alternativen, sonst `[]` |
| GET | `/api/events` | SSE-Stream: Events `disruption` und `elevator` |
| POST | `/api/login` | Test-Login, Body `{"username": "...", "password": "..."}` |
| POST | `/admin/disruption` | Störung setzen (`delay` mit `delayMinutes` 1–999, oder `cancel`) |
| DELETE | `/admin/disruption/{connectionId}` | Störung aufheben (Event `type: "resolved"`) |
| GET | `/admin/disruptions` | aktive Störungen |
| POST | `/admin/elevator-outage` | Aufzug außer Betrieb, Body `{"stopId": "..."}` |
| DELETE | `/admin/elevator-outage/{stopId}` | Aufzug wieder in Betrieb |
| GET | `/admin/elevator-outages` | aktuelle Aufzugsstörungen |

Jede Verbindung in den Antworten enthält:

| Feld | Inhalt |
|---|---|
| `id`, `from`, `to` | ID, Namen von Start und Ziel |
| `departure`, `arrival`, `duration` | Abfahrt, Ankunft, Dauer |
| `transfers`, `via` | Umstiege, Namen der Umstiegsorte |
| `status`, `delayMinutes` | Störungsstatus (`ok`, `delay`, `cancel`) |
| `accessible`, `mode` | barrierefrei, Verkehrsmittel (`Zug`/`Bus`) |
| `operator` | Verkehrsanbieter, z. B. `{"id": "mrb", "name": "Mostviertel Regionalbus", "short": "MRB"}` |
| `stopIds` | Start, Via, Ziel als IDs |
| `elevatorOutages` | Namen betroffener Orte, sonst leer |

**Verkehrsanbieter:** Alle Züge fährt die ÖBB (Badge `🚆 ÖBB`). Busse fährt
der ÖBB-Postbus (`🚌 PB`). Busse, die St. Pölten Hbf als Start, Ziel oder
Via-Halt haben, fährt der (ausgedachte) Mostviertel Regionalbus (`🚌 MRB`).

Das Event `elevator` enthält `stopId`, `stopName` und `status` (`out` oder
`resolved`). Es wird nur bei einer Änderung gesendet.

## Test-Login (Sprint 4)

> **Nur Demo, nicht für den öffentlichen Betrieb.** Die Zugänge stehen fest
> im Code (`users.go`), Passwörter im Klartext, es gibt keine Sitzung auf dem
> Server. Keine echten Passwörter verwenden.

| Benutzername | Passwort | Anzeigename |
|---|---|---|
| `demo` | `demo123` | Demo-Fahrgast |
| `pendler` | `pendler123` | Paula Pendlerin |

`POST /api/login` prüft nur Benutzername und Passwort. Erfolg: 200 mit
`{"username", "name"}` (nie das Passwort). Falsche Daten: 401 mit derselben
Meldung für unbekannten Nutzer und falsches Passwort. Fehlende Angaben oder
kaputtes JSON: 400. Beim Benutzernamen zählen Groß-/Kleinschreibung und
Leerzeichen am Rand nicht. Suchen und Beobachten gehen weiterhin ohne Login
(US08), nur spätere Zusatzfunktionen wie Favoriten sollen ihn brauchen.

**In der Fahrgast-Ansicht:** Oben rechts **Anmelden** öffnet einen Dialog.
Nach der Anmeldung steht dort der Name mit **Abmelden**. Der Browser merkt
sich die Anmeldung (`localStorage`, übersteht Neuladen und gilt in allen Tabs).
Funktionen, die eine Anmeldung brauchen, rufen in `app.js`
`requireLogin("Favoriten", aktion)` auf: Ohne Anmeldung öffnet sich der Dialog
mit dem Hinweis „Für Favoriten bitte anmelden.“, danach läuft die Aktion.

## Favoriten (Sprint 4, US09)

Regelmäßige Strecken lassen sich als Favorit speichern, damit man sie nicht
jedes Mal neu eingeben muss. Ein Favorit ist **Start + Ziel + „Nur
barrierefreie“** (ohne Uhrzeit). Favoriten brauchen eine Anmeldung und gelten
je Nutzer; der Browser speichert sie (`localStorage`), der Server kennt sie nicht.

1. Start und Ziel aus der Liste wählen, dann **☆ Als Favorit speichern**.
   Ohne Anmeldung öffnet sich zuerst der Anmeldedialog, danach wird gespeichert.
2. Über dem Formular erscheint **Meine Favoriten**. Tippen auf einen Favoriten
   füllt Start, Ziel und Filter aus und sucht sofort (mit der eingestellten Uhrzeit).
3. **✕** entfernt einen Favoriten. Ist die Strecke im Formular schon gespeichert,
   zeigt der Button **★ Als Favorit gespeichert**; erneutes Tippen entfernt sie.

Höchstens 10 Favoriten je Nutzer. Nach dem Abmelden sind die Favoriten
ausgeblendet und beim nächsten Anmelden desselben Nutzers wieder da.

Fehler liefern HTTP 400 mit `{"error": "..."}`, etwa bei unbekannter ID,
ungültigen Parametern oder kaputtem JSON. Beim Aufheben von etwas, das gar
nicht gestört ist, kommt 404.

## Projektstruktur

```
main.go            Server-Start, Routing, embed
data.go            Datenmodell, Orte, Routenvarianten (inkl. Bus), Generierung
search.go          /api/stops, /api/connections, JSON einer Verbindung
events.go          Verspätungen/Ausfälle, SSE-Broker, Admin-Endpunkte
elevators.go       Aufzugsstörungen je Ort, Admin-Endpunkte
alternatives.go    /api/alternatives
users.go           Test-Login: Demo-Zugänge, /api/login
*_test.go          Unit-Tests
static/
  index.html       Fahrgast-Ansicht (Tabs Suche / Beobachtet)
  shared.js        gemeinsame Hilfen und Badge-Komponente (auch Admin)
  app.js           Logik der Fahrgast-Ansicht inkl. Benachrichtigungsregeln und Test-Login
  style.css        Styling
  admin.html       Demo-Seite: Verspätungen, Ausfälle, Aufzüge
AGENTS.md          Hinweise für Weiterentwicklung
```

## Hinweise

- Der Fahrplan wiederholt sich täglich (05:00–23:00), ein Datum spielt keine
  Rolle. Nach der letzten Abfahrt gibt es keine Verbindungen des Folgetags.
- Beobachtete Verbindungen merkt sich nur der Browser (`localStorage`).
  Störungen liegen im Speicher des Servers. Nach einem Neustart sind sie weg,
  bis auf den voreingestellten Aufzug in St. Pölten Hbf.
- Beim Laden und nach einem Verbindungsabbruch gleicht die Seite den Status
  der beobachteten Verbindungen mit dem Server ab. Verpasste Störungen werden
  dann nach denselben Regeln gemeldet.
