package main

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

// resetElevators stellt den Startzustand her (nur die voreingestellte Störung).
func resetElevators() {
	elevatorMu.Lock()
	elevatorOutages = map[string]bool{presetElevatorOutage: true}
	elevatorMu.Unlock()
}

func TestElevatorAffectedConnections(t *testing.T) {
	resetElevators()
	defer resetElevators()

	direct := connectionsByID["wien-hbf_linz-hbf_r1_0730"]      // Wien Hbf → Linz Hbf, direkt
	viaStp := connectionsByID["wien-hbf_linz-hbf_r3_0730"]      // über St. Pölten Hbf
	viaMeid := connectionsByID["wien-hbf_linz-hbf_r2_0715"]     // über Wien Meidling
	toStp := connectionsByID["wien-hbf_st-poelten-hbf_r1_0800"] // Ziel St. Pölten Hbf
	fromStp := connectionsByID["st-poelten-hbf_linz-hbf_r1_0800"]

	// Voreingestellt: St. Pölten Hbf betrifft Via, Ziel und Start
	if got := elevatorOutageNames(viaStp); !slices.Equal(got, []string{"St. Pölten Hbf"}) {
		t.Errorf("Via St. Pölten: %v", got)
	}
	if !hasElevatorOutage(toStp) || !hasElevatorOutage(fromStp) {
		t.Errorf("Start/Ziel St. Pölten nicht erkannt")
	}
	if hasElevatorOutage(direct) || hasElevatorOutage(viaMeid) {
		t.Errorf("nicht betroffene Verbindung als betroffen erkannt")
	}
	if got := elevatorOutageNames(direct); got == nil || len(got) != 0 {
		t.Errorf("ohne Störung muss eine leere Liste kommen, got %#v", got)
	}

	// Neue Störung in Wien Hbf betrifft alle Verbindungen ab Wien Hbf
	setElevatorOutage("wien-hbf", true)
	if got := elevatorOutageNames(viaStp); !slices.Equal(got, []string{"Wien Hbf", "St. Pölten Hbf"}) {
		t.Errorf("zwei Störungen: %v", got)
	}
	if !hasElevatorOutage(direct) {
		t.Errorf("Start Wien Hbf nicht erkannt")
	}
	setElevatorOutage("wien-hbf", false)
	if hasElevatorOutage(direct) {
		t.Errorf("nach Reparatur noch betroffen")
	}

	// Rückmeldung in der API
	list := toJSONList([]Connection{viaStp, direct})
	if len(list[0].ElevatorOutages) != 1 || len(list[1].ElevatorOutages) != 0 {
		t.Errorf("API elevatorOutages: %v / %v", list[0].ElevatorOutages, list[1].ElevatorOutages)
	}
}

func TestElevatorAPI(t *testing.T) {
	resetElevators()
	defer resetElevators()
	srv := httptest.NewServer(newMux())
	defer srv.Close()

	// Liste enthält die voreingestellte Störung
	resp, _ := http.Get(srv.URL + "/admin/elevator-outages")
	var list []elevatorEvent
	decodeJSON(t, resp, &list)
	if len(list) != 1 || list[0].StopID != presetElevatorOutage || list[0].StopName != "St. Pölten Hbf" {
		t.Errorf("Startliste: %+v", list)
	}

	// Fehlerfälle
	for _, body := range []string{`{"stopId": "graz"}`, `{}`, `kein json`} {
		if code, _ := doRequest(t, "POST", srv.URL+"/admin/elevator-outage", body); code != http.StatusBadRequest {
			t.Errorf("POST %s: status %d, want 400", body, code)
		}
	}
	if code, _ := doRequest(t, "DELETE", srv.URL+"/admin/elevator-outage/graz", ""); code != http.StatusBadRequest {
		t.Errorf("DELETE unbekannt: status %d, want 400", code)
	}
	if code, _ := doRequest(t, "DELETE", srv.URL+"/admin/elevator-outage/baden", ""); code != http.StatusNotFound {
		t.Errorf("DELETE ohne Störung: status %d, want 404", code)
	}

	// Ausfall setzen und aufheben
	code, ev := doRequest(t, "POST", srv.URL+"/admin/elevator-outage", `{"stopId": "wien-meidling"}`)
	if code != http.StatusOK || ev["status"] != "out" || ev["stopName"] != "Wien Meidling" {
		t.Errorf("POST: %d %v", code, ev)
	}
	resp, _ = http.Get(srv.URL + "/api/connections?from=wien-hbf&to=linz-hbf&time=07:15&mode=departure")
	var conns []connectionJSON
	decodeJSON(t, resp, &conns)
	if conns[0].ID != "wien-hbf_linz-hbf_r2_0715" || !slices.Equal(conns[0].ElevatorOutages, []string{"Wien Meidling"}) {
		t.Errorf("Suche zeigt Aufzugsstörung nicht: %+v", conns[0])
	}
	code, ev = doRequest(t, "DELETE", srv.URL+"/admin/elevator-outage/wien-meidling", "")
	if code != http.StatusOK || ev["status"] != "resolved" {
		t.Errorf("DELETE: %d %v", code, ev)
	}
}
