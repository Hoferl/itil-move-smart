package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOperatorFor(t *testing.T) {
	tests := []struct {
		name    string
		mode    string
		stopIDs []string
		want    string
	}{
		{"Zug", modeTrain, []string{"wien-hbf", "st-poelten-hbf"}, "oebb"},
		{"Bus mit St. Pölten als Start", modeBus, []string{"st-poelten-hbf", "linz-hbf"}, "mrb"},
		{"Bus mit St. Pölten als Ziel", modeBus, []string{"wien-hbf", "st-poelten-hbf"}, "mrb"},
		{"Bus mit St. Pölten als Via", modeBus, []string{"wien-hbf", "st-poelten-hbf", "linz-hbf"}, "mrb"},
		{"Bus ohne St. Pölten", modeBus, []string{"baden", "wiener-neustadt-hbf"}, "postbus"},
	}
	for _, tt := range tests {
		if got := operatorFor(tt.mode, tt.stopIDs); got != tt.want {
			t.Errorf("%s: operatorFor = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestOperatorsInData(t *testing.T) {
	for _, c := range connections {
		op, ok := operators[c.OperatorID]
		if !ok || op.ID != c.OperatorID || op.Name == "" || op.Short == "" {
			t.Fatalf("%s: unbekannter Anbieter %q", c.ID, c.OperatorID)
		}
		if want := operatorFor(c.Mode, c.StopIDs()); c.OperatorID != want {
			t.Errorf("%s: Anbieter %q, want %q", c.ID, c.OperatorID, want)
		}
	}
	// Stichproben aus den Testdaten
	for id, want := range map[string]string{
		"wien-hbf_st-poelten-hbf_bus_0740":   "mrb",
		"st-poelten-hbf_wien-hbf_bus_0740":   "mrb",
		"wien-hbf_st-poelten-hbf_r1_0800":    "oebb",
		"baden_wiener-neustadt-hbf_bus_0740": "postbus",
		"wien-hbf_linz-hbf_bus_0740":         "postbus",
		"wiener-neustadt-hbf_baden_r1_0700":  "oebb",
	} {
		if got := connectionsByID[id].OperatorID; got != want {
			t.Errorf("%s: %q, want %q", id, got, want)
		}
	}
}

func TestOperatorInAPI(t *testing.T) {
	resetDisruptions()
	resetElevators()
	srv := httptest.NewServer(newMux())
	defer srv.Close()

	// /api/connections: Bus nach St. Pölten → MRB, Zug → ÖBB
	resp, _ := http.Get(srv.URL + "/api/connections?from=wien-hbf&to=st-poelten-hbf&time=07:30&mode=departure")
	var list []connectionJSON
	decodeJSON(t, resp, &list)
	seen := map[string]Operator{}
	for _, c := range list {
		seen[c.Mode] = c.Operator
	}
	if seen[modeBus] != (Operator{"mrb", "Mostviertel Regionalbus", "MRB"}) || seen[modeTrain] != (Operator{"oebb", "ÖBB", "ÖBB"}) {
		t.Errorf("Anbieter in /api/connections: %+v", seen)
	}

	// /api/alternatives liefert das Feld ebenfalls (roh geprüft, inkl. JSON-Namen)
	resp, _ = http.Get(srv.URL + "/api/alternatives?connectionId=baden_wiener-neustadt-hbf_r1_0730")
	var raw []map[string]any
	decodeJSON(t, resp, &raw)
	if len(raw) == 0 {
		t.Fatal("keine Alternativen")
	}
	for _, a := range raw {
		op, ok := a["operator"].(map[string]any)
		if !ok || op["id"] == "" || op["name"] == "" || op["short"] == "" {
			t.Errorf("operator fehlt in /api/alternatives: %v", a)
		}
	}
}
