package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func stopIDs(s []Stop) []string {
	ids := []string{}
	for _, st := range s {
		ids = append(ids, st.ID)
	}
	return ids
}

func TestSearchStops(t *testing.T) {
	tests := []struct {
		q    string
		want []string
	}{
		{"", stopIDs(stops)}, // leer → alle
		{"wien", []string{"wien-hbf", "wien-meidling", "wiener-neustadt-hbf"}},
		{"WIEN HBF", []string{"wien-hbf"}},      // Groß-/Kleinschreibung egal
		{"pölten", []string{"st-poelten-hbf"}},  // Umlaut
		{"Poelten", []string{"st-poelten-hbf"}}, // ausgeschriebener Umlaut
		{"MÖD", []string{"moedling"}},           // Umlaut in Großbuchstaben
		{"  baden ", []string{"baden"}},         // Leerzeichen ignorieren
		{"hbf", []string{"wien-hbf", "wiener-neustadt-hbf", "st-poelten-hbf", "linz-hbf"}},
		{"salzburg", []string{}},
	}
	for _, tt := range tests {
		got := stopIDs(searchStops(tt.q))
		if len(got) != len(tt.want) {
			t.Errorf("searchStops(%q) = %v, want %v", tt.q, got, tt.want)
			continue
		}
		for i := range got {
			if got[i] != tt.want[i] {
				t.Errorf("searchStops(%q) = %v, want %v", tt.q, got, tt.want)
				break
			}
		}
	}
}

func TestSearchDeparture(t *testing.T) {
	res, err := searchConnections("wien-hbf", "linz-hbf", "07:10", "departure", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != maxResults {
		t.Fatalf("got %d results, want %d", len(res), maxResults)
	}
	for i, c := range res {
		if c.From != "wien-hbf" || c.To != "linz-hbf" {
			t.Errorf("falsche Strecke: %+v", c)
		}
		if c.Departure < 7*60+10 {
			t.Errorf("Abfahrt %s vor 07:10", formatTime(c.Departure))
		}
		if i > 0 && c.Departure < res[i-1].Departure {
			t.Errorf("nicht aufsteigend sortiert")
		}
	}
	// Erste Verbindung ab 07:10 ist die 2. Variante um 07:15.
	if got := formatTime(res[0].Departure); got != "07:15" {
		t.Errorf("erste Abfahrt = %s, want 07:15", got)
	}
	// Abfahrt genau zur gesuchten Zeit zählt mit ("ab").
	res, _ = searchConnections("wien-hbf", "linz-hbf", "07:30", "departure", false)
	if formatTime(res[0].Departure) != "07:30" {
		t.Errorf("Abfahrt genau um 07:30 fehlt")
	}
}

func TestSearchDepartureEndOfDay(t *testing.T) {
	res, err := searchConnections("wien-hbf", "linz-hbf", "23:30", "departure", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 0 {
		t.Errorf("nach letzter Abfahrt erwartet 0 Ergebnisse, got %d", len(res))
	}
}

func TestSearchArrival(t *testing.T) {
	const limit = 9 * 60 // 09:00
	res, err := searchConnections("linz-hbf", "wien-hbf", "09:00", "arrival", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != maxResults {
		t.Fatalf("got %d results, want %d", len(res), maxResults)
	}
	latest := 0
	for i, c := range res {
		if c.Arrival > limit {
			t.Errorf("Ankunft %s nach 09:00", formatTime(c.Arrival))
		}
		if i > 0 && c.Departure < res[i-1].Departure {
			t.Errorf("nicht aufsteigend nach Abfahrt sortiert")
		}
		latest = max(latest, c.Arrival)
	}
	// Es muss die späteste mögliche Ankunft dabei sein: keine nicht gewählte
	// Verbindung darf später (aber noch vor 09:00) ankommen als die früheste gewählte.
	earliest := res[0].Arrival
	for _, c := range res {
		earliest = min(earliest, c.Arrival)
	}
	chosen := map[string]bool{}
	for _, c := range res {
		chosen[c.ID] = true
	}
	for _, c := range connections {
		if c.From == "linz-hbf" && c.To == "wien-hbf" && c.Arrival <= limit && !chosen[c.ID] && c.Arrival > earliest {
			t.Errorf("Verbindung %s (Ankunft %s) fehlt", c.ID, formatTime(c.Arrival))
		}
	}
}

func TestSearchArrivalEarlyMorning(t *testing.T) {
	res, err := searchConnections("wien-hbf", "linz-hbf", "05:30", "arrival", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 0 {
		t.Errorf("vor erster Ankunft erwartet 0 Ergebnisse, got %d", len(res))
	}
}

func TestSearchErrors(t *testing.T) {
	tests := []struct{ name, from, to, time, mode string }{
		{"unbekannter Start", "graz", "linz-hbf", "08:00", "departure"},
		{"unbekanntes Ziel", "wien-hbf", "", "08:00", "departure"},
		{"Start gleich Ziel", "wien-hbf", "wien-hbf", "08:00", "departure"},
		{"Zeit fehlt", "wien-hbf", "linz-hbf", "", "departure"},
		{"Zeit ungültig", "wien-hbf", "linz-hbf", "25:00", "departure"},
		{"Zeit kein Format", "wien-hbf", "linz-hbf", "acht", "departure"},
		{"Modus ungültig", "wien-hbf", "linz-hbf", "08:00", "jetzt"},
		{"Modus fehlt", "wien-hbf", "linz-hbf", "08:00", ""},
	}
	for _, tt := range tests {
		if _, err := searchConnections(tt.from, tt.to, tt.time, tt.mode, false); err == nil {
			t.Errorf("%s: Fehler erwartet", tt.name)
		}
	}
}

func TestConnectionsHandler(t *testing.T) {
	srv := httptest.NewServer(newMux())
	defer srv.Close()

	// Erfolgsfall: JSON-Felder vorhanden.
	resp, err := http.Get(srv.URL + "/api/connections?from=wien-hbf&to=st-poelten-hbf&time=08:00&mode=departure")
	if err != nil {
		t.Fatal(err)
	}
	var list []connectionJSON
	json.NewDecoder(resp.Body).Decode(&list)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(list) != maxResults {
		t.Fatalf("status %d, %d Ergebnisse", resp.StatusCode, len(list))
	}
	c := list[0]
	if c.Departure != "08:00" || c.Arrival != "08:26" || c.Duration != 26 || c.Status != "ok" || c.Via == nil {
		t.Errorf("unerwartete Verbindung: %+v", c)
	}

	// Fehlerfall: HTTP 400 mit JSON-Fehlermeldung.
	resp, err = http.Get(srv.URL + "/api/connections?from=wien-hbf&to=wien-hbf&time=08:00&mode=departure")
	if err != nil {
		t.Fatal(err)
	}
	var e map[string]string
	json.NewDecoder(resp.Body).Decode(&e)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest || e["error"] == "" {
		t.Errorf("status %d, body %v; want 400 mit error", resp.StatusCode, e)
	}
}

func TestDataConsistency(t *testing.T) {
	// Jedes Paar von Orten hat in beiden Richtungen Verbindungen.
	for _, a := range stops {
		for _, b := range stops {
			if a.ID == b.ID {
				continue
			}
			res, _ := searchConnections(a.ID, b.ID, "05:00", "departure", false)
			if len(res) == 0 {
				t.Errorf("keine Verbindung %s → %s", a.ID, b.ID)
			}
		}
	}
	if len(connectionsByID) != len(connections) {
		t.Errorf("Verbindungs-IDs nicht eindeutig")
	}

	// Je Richtung: mind. eine barrierefreie und eine nicht barrierefreie
	// Variante sowie ein Bus; Via-Orte sind gültige Stop-IDs.
	type info struct{ accessible, notAccessible, bus bool }
	byPair := map[[2]string]*info{}
	for _, c := range connections {
		key := [2]string{c.From, c.To}
		if byPair[key] == nil {
			byPair[key] = &info{}
		}
		in := byPair[key]
		in.accessible = in.accessible || c.Accessible
		in.notAccessible = in.notAccessible || !c.Accessible
		if c.Mode == modeBus {
			in.bus = true
			if !c.Accessible || len(c.Via) != 0 {
				t.Errorf("Bus %s muss direkt und barrierefrei sein", c.ID)
			}
		} else if c.Mode != modeTrain {
			t.Errorf("%s: unbekanntes Verkehrsmittel %q", c.ID, c.Mode)
		}
		for _, id := range c.Via {
			if _, ok := stopsByID[id]; !ok || id == c.From || id == c.To {
				t.Errorf("%s: ungültiger Via-Ort %q", c.ID, id)
			}
		}
		if c.Transfers != len(c.Via) {
			t.Errorf("%s: Umstiege %d, Via %v", c.ID, c.Transfers, c.Via)
		}
	}
	for key, in := range byPair {
		if !in.accessible || !in.notAccessible || !in.bus {
			t.Errorf("%v: barrierefrei=%v, nicht barrierefrei=%v, Bus=%v", key, in.accessible, in.notAccessible, in.bus)
		}
	}
	if len(byPair) != len(stops)*(len(stops)-1) {
		t.Errorf("%d Richtungen, erwartet %d", len(byPair), len(stops)*(len(stops)-1))
	}

	// Bus ist langsamer als der schnellste Zug
	bus := connectionsByID["wien-hbf_linz-hbf_bus_0740"]
	if bus.Mode != modeBus || bus.Duration() <= 75 {
		t.Errorf("Bus Wien → Linz: %+v", bus)
	}
}

func TestSearchAccessible(t *testing.T) {
	all, _ := searchConnections("wien-hbf", "linz-hbf", "07:00", "departure", false)
	acc, err := searchConnections("wien-hbf", "linz-hbf", "07:00", "departure", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(acc) != maxResults {
		t.Fatalf("barrierefrei: %d Ergebnisse, want %d", len(acc), maxResults)
	}
	hasBus := false
	for i, c := range acc {
		if !c.Accessible {
			t.Errorf("%s ist nicht barrierefrei", c.ID)
		}
		if i > 0 && c.Departure < acc[i-1].Departure {
			t.Errorf("nicht aufsteigend sortiert")
		}
		hasBus = hasBus || c.Mode == modeBus
	}
	if !hasBus {
		t.Errorf("Bus fehlt in barrierefreien Ergebnissen")
	}
	// Ohne Filter ist auch eine nicht barrierefreie dabei (r3 07:30 über St. Pölten).
	foundNotAccessible := false
	for _, c := range all {
		foundNotAccessible = foundNotAccessible || !c.Accessible
	}
	if !foundNotAccessible {
		t.Errorf("ohne Filter keine nicht barrierefreie Verbindung: %v", all)
	}
	// Ankunft-Modus mit Filter
	arr, _ := searchConnections("linz-hbf", "wien-hbf", "12:00", "arrival", true)
	for _, c := range arr {
		if !c.Accessible || c.Arrival > 12*60 {
			t.Errorf("Ankunft-Filter: %+v", c)
		}
	}
	if len(arr) != maxResults {
		t.Errorf("Ankunft-Filter: %d Ergebnisse", len(arr))
	}

	// Parameter über die API
	if _, err := parseAccessible("ja"); err == nil {
		t.Errorf("accessible=ja: Fehler erwartet")
	}
	srv := httptest.NewServer(newMux())
	defer srv.Close()
	resp, _ := http.Get(srv.URL + "/api/connections?from=wien-hbf&to=linz-hbf&time=07:00&mode=departure&accessible=true")
	var list []connectionJSON
	json.NewDecoder(resp.Body).Decode(&list)
	resp.Body.Close()
	if len(list) != maxResults || !list[0].Accessible || list[0].Mode == "" || len(list[0].StopIDs) < 2 {
		t.Errorf("API-Antwort: %+v", list)
	}
	resp, _ = http.Get(srv.URL + "/api/connections?from=wien-hbf&to=linz-hbf&time=07:00&mode=departure&accessible=ja")
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("accessible=ja: status %d, want 400", resp.StatusCode)
	}
}
