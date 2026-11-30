package main

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func ids(list []Connection) []string {
	out := []string{}
	for _, c := range list {
		out = append(out, c.ID)
	}
	return out
}

func setDisruption(id, typ string, delay int) {
	disruptionsMu.Lock()
	disruptions[id] = Disruption{ConnectionID: id, Type: typ, DelayMinutes: delay}
	disruptionsMu.Unlock()
}

// Ausgangslage für die meisten Tests: Wien Hbf → Linz Hbf, 07:30 direkt.
// Kandidaten (Abfahrt 07:30–09:00), nach Ankunft sortiert:
//
//	r3 07:30 → 09:08 (über St. Pölten, nicht barrierefrei, Aufzug St. Pölten gestört)
//	r1 08:00 → 09:15 (barrierefrei)
//	bus 07:40 → 09:25 (barrierefrei)
//	r2 08:15 → 09:40 (über Wien Meidling, barrierefrei)
//
// r2 07:15 → 08:40 käme am frühesten an, fährt aber vor der gestörten Verbindung ab.
const altOrig = "wien-hbf_linz-hbf_r1_0730"

func alternativesFor(t *testing.T, id string, accessible bool) []string {
	t.Helper()
	return ids(findAlternatives(connectionsByID[id], accessible))
}

func TestAlternativesRules(t *testing.T) {
	resetDisruptions()
	resetElevators()
	defer resetDisruptions()
	defer resetElevators()

	// Regeln 1, 2, 5: nicht sich selbst, nicht früher abfahrend (r2 07:15),
	// nach Ankunft sortiert (r1 08:00 vor Bus 07:40), höchstens 2.
	if got := alternativesFor(t, altOrig, false); !slices.Equal(got, []string{"wien-hbf_linz-hbf_r3_0730", "wien-hbf_linz-hbf_r1_0800"}) {
		t.Errorf("ohne Filter: %v", got)
	}

	// Regel 4: barrierefrei → r3 fällt weg (nicht barrierefrei)
	if got := alternativesFor(t, altOrig, true); !slices.Equal(got, []string{"wien-hbf_linz-hbf_r1_0800", "wien-hbf_linz-hbf_bus_0740"}) {
		t.Errorf("barrierefrei: %v", got)
	}

	// Regel 3: ausgefallene und > 5 min verspätete Verbindungen fallen weg
	setDisruption("wien-hbf_linz-hbf_r1_0800", "cancel", 0)
	setDisruption("wien-hbf_linz-hbf_bus_0740", "delay", 6)
	if got := alternativesFor(t, altOrig, true); !slices.Equal(got, []string{"wien-hbf_linz-hbf_r2_0815", "wien-hbf_linz-hbf_r1_0830"}) {
		t.Errorf("Regel 3: %v", got)
	}

	// Regel 3/5: genau 5 min Verspätung ist erlaubt und zählt zur Ankunft
	resetDisruptions()
	setDisruption("wien-hbf_linz-hbf_r3_0730", "delay", 5) // 09:08 → 09:13, bleibt vor r1 09:15
	setDisruption("wien-hbf_linz-hbf_r1_0800", "delay", 5) // 09:15 → 09:20, bleibt vor Bus 09:25
	if got := alternativesFor(t, altOrig, false); !slices.Equal(got, []string{"wien-hbf_linz-hbf_r3_0730", "wien-hbf_linz-hbf_r1_0800"}) {
		t.Errorf("5 min Verspätung: %v", got)
	}
	setDisruption("wien-hbf_linz-hbf_r2_0815", "delay", 5) // 09:40 → 09:45, gleich wie r1 08:30 → früher abfahrend zuerst
	setDisruption("wien-hbf_linz-hbf_r3_0730", "cancel", 0)
	setDisruption("wien-hbf_linz-hbf_r1_0800", "cancel", 0)
	setDisruption("wien-hbf_linz-hbf_bus_0740", "cancel", 0)
	if got := alternativesFor(t, altOrig, false); !slices.Equal(got, []string{"wien-hbf_linz-hbf_r2_0815", "wien-hbf_linz-hbf_r1_0830"}) {
		t.Errorf("tatsächliche Ankunft: %v", got)
	}
	resetDisruptions()

	// Regel 4: Aufzugsstörung an einem Ort der Alternative schließt sie aus
	setElevatorOutage("wien-meidling", true)
	setDisruption("wien-hbf_linz-hbf_r1_0800", "cancel", 0)
	setDisruption("wien-hbf_linz-hbf_bus_0740", "cancel", 0)
	got := alternativesFor(t, altOrig, true) // r2 08:15 über Meidling fällt weg
	if !slices.Equal(got, []string{"wien-hbf_linz-hbf_r1_0830", "wien-hbf_linz-hbf_r1_0900"}) {
		t.Errorf("Aufzug Meidling: %v", got)
	}
	// Ohne Filter ist die Aufzugsstörung egal
	if got := alternativesFor(t, altOrig, false); !slices.Contains(got, "wien-hbf_linz-hbf_r3_0730") {
		t.Errorf("ohne Filter: %v", got)
	}
}

func TestAlternativesWindow(t *testing.T) {
	resetDisruptions()
	resetElevators()
	defer resetDisruptions()

	// St. Pölten → Linz 07:00: alles bis 08:30 ausfallen lassen außer 08:30 (= genau +90 min)
	orig := "st-poelten-hbf_linz-hbf_r1_0700"
	for _, id := range []string{"r1_0730", "r1_0800", "r2_0715", "r2_0815", "bus_0740"} {
		setDisruption("st-poelten-hbf_linz-hbf_"+id, "cancel", 0)
	}
	if got := alternativesFor(t, orig, false); !slices.Equal(got, []string{"st-poelten-hbf_linz-hbf_r1_0830"}) {
		t.Errorf("Grenze +90 min: %v", got)
	}
	// Ohne 08:30 bleibt nichts: 09:00 liegt außerhalb (+120 min) → leere Liste
	setDisruption("st-poelten-hbf_linz-hbf_r1_0830", "cancel", 0)
	if got := alternativesFor(t, orig, false); len(got) != 0 {
		t.Errorf("außerhalb des Fensters: %v", got)
	}
}

func TestAlternativesEmpty(t *testing.T) {
	resetDisruptions()
	resetElevators()
	defer resetElevators()

	// Letzte Abfahrt des Tages: keine spätere Verbindung
	if got := findAlternatives(connectionsByID["wien-hbf_linz-hbf_r1_2300"], false); got == nil || len(got) != 0 {
		t.Errorf("letzte Abfahrt: %#v", got)
	}
	// Aufzug am Start gestört: barrierefrei geht nichts mehr, ohne Filter schon
	setElevatorOutage("wien-hbf", true)
	if got := alternativesFor(t, altOrig, true); len(got) != 0 {
		t.Errorf("Aufzug am Start, barrierefrei: %v", got)
	}
	if got := alternativesFor(t, altOrig, false); len(got) != maxAlternatives {
		t.Errorf("Aufzug am Start, ohne Filter: %v", got)
	}
}

func TestAlternativesProperties(t *testing.T) {
	// Für viele Verbindungen und beide Modi: alle Regeln gelten für jedes Ergebnis.
	resetDisruptions()
	resetElevators()
	defer resetDisruptions()
	setDisruption("baden_linz-hbf_r1_1000", "cancel", 0)
	setDisruption("baden_linz-hbf_r2_1015", "delay", 3)

	for _, orig := range connections {
		if orig.Departure%120 != 0 { // Stichprobe, damit der Test schnell bleibt
			continue
		}
		for _, acc := range []bool{false, true} {
			alts := findAlternatives(orig, acc)
			if len(alts) > maxAlternatives {
				t.Fatalf("%s: %d Alternativen", orig.ID, len(alts))
			}
			for i, a := range alts {
				status, delay := connectionStatus(a.ID)
				switch {
				case a.ID == orig.ID, a.From != orig.From, a.To != orig.To:
					t.Errorf("%s: Regel 1 verletzt durch %s", orig.ID, a.ID)
				case a.Departure < orig.Departure, a.Departure > orig.Departure+alternativeWindowMinutes:
					t.Errorf("%s: Regel 2 verletzt durch %s", orig.ID, a.ID)
				case status == "cancel", delay > 5:
					t.Errorf("%s: Regel 3 verletzt durch %s", orig.ID, a.ID)
				case acc && (!a.Accessible || hasElevatorOutage(a)):
					t.Errorf("%s: Regel 4 verletzt durch %s", orig.ID, a.ID)
				case i > 0 && actualArrival(a) < actualArrival(alts[i-1]):
					t.Errorf("%s: Regel 5 verletzt", orig.ID)
				}
			}
		}
	}
}

func TestAlternativesHandler(t *testing.T) {
	resetDisruptions()
	resetElevators()
	srv := httptest.NewServer(newMux())
	defer srv.Close()

	resp, _ := http.Get(srv.URL + "/api/alternatives?connectionId=" + altOrig + "&accessible=true")
	var list []connectionJSON
	decodeJSON(t, resp, &list)
	if resp.StatusCode != http.StatusOK || len(list) != 2 || list[1].Mode != modeBus || !list[1].Accessible {
		t.Errorf("status %d, %+v", resp.StatusCode, list)
	}

	// Leere Liste ist kein Fehler und kommt als [] (nicht null)
	resp, _ = http.Get(srv.URL + "/api/alternatives?connectionId=wien-hbf_linz-hbf_r1_2300")
	var raw []any
	decodeJSON(t, resp, &raw)
	if resp.StatusCode != http.StatusOK || raw == nil || len(raw) != 0 {
		t.Errorf("leere Liste: status %d, %#v", resp.StatusCode, raw)
	}

	for _, q := range []string{"connectionId=gibt-es-nicht", "", "connectionId=" + altOrig + "&accessible=ja"} {
		resp, _ := http.Get(srv.URL + "/api/alternatives?" + q)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%q: status %d, want 400", q, resp.StatusCode)
		}
	}
}
