package main

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const testConnID = "wien-hbf_linz-hbf_r1_0730"

func resetDisruptions() {
	disruptionsMu.Lock()
	disruptions = map[string]Disruption{}
	disruptionsMu.Unlock()
}

func doRequest(t *testing.T, method, url, body string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func decodeJSON(t *testing.T, resp *http.Response, v any) {
	t.Helper()
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		t.Fatal(err)
	}
}

func TestShouldNotify(t *testing.T) {
	tests := []struct {
		typ   string
		delay int
		want  bool
	}{
		{"delay", 1, false},
		{"delay", 5, false}, // genau 5 min: keine Benachrichtigung
		{"delay", 6, true},
		{"delay", 20, true},
		{"cancel", 0, true},
		{"resolved", 0, false},
	}
	for _, tt := range tests {
		if got := shouldNotify(tt.typ, tt.delay); got != tt.want {
			t.Errorf("shouldNotify(%q, %d) = %v, want %v", tt.typ, tt.delay, got, tt.want)
		}
	}
}

func TestDisruptionAPI(t *testing.T) {
	resetDisruptions()
	srv := httptest.NewServer(newMux())
	defer srv.Close()

	// Ungültige Anfragen → 400
	bad := []string{
		`{"connectionId": "gibt-es-nicht", "type": "cancel"}`,
		`{"connectionId": "` + testConnID + `", "type": "explosion"}`,
		`{"connectionId": "` + testConnID + `", "type": "delay", "delayMinutes": 0}`,
		`kein json`,
	}
	for _, body := range bad {
		if code, _ := doRequest(t, "POST", srv.URL+"/admin/disruption", body); code != http.StatusBadRequest {
			t.Errorf("POST %s: status %d, want 400", body, code)
		}
	}

	// Verspätung setzen
	code, ev := doRequest(t, "POST", srv.URL+"/admin/disruption",
		`{"connectionId": "`+testConnID+`", "type": "delay", "delayMinutes": 10}`)
	if code != http.StatusOK || ev["type"] != "delay" || ev["notify"] != true || ev["departure"] != "07:30" {
		t.Fatalf("POST delay: status %d, body %v", code, ev)
	}
	if s, d := connectionStatus(testConnID); s != "delay" || d != 10 {
		t.Errorf("Status = %s/%d, want delay/10", s, d)
	}

	// Überschreiben mit Ausfall
	doRequest(t, "POST", srv.URL+"/admin/disruption", `{"connectionId": "`+testConnID+`", "type": "cancel", "delayMinutes": 7}`)
	if s, d := connectionStatus(testConnID); s != "cancel" || d != 0 {
		t.Errorf("Status = %s/%d, want cancel/0", s, d)
	}

	// Suche zeigt den Status
	resp, _ := http.Get(srv.URL + "/api/connections?from=wien-hbf&to=linz-hbf&time=07:30&mode=departure")
	var list []connectionJSON
	json.NewDecoder(resp.Body).Decode(&list)
	resp.Body.Close()
	if len(list) == 0 || list[0].ID != testConnID || list[0].Status != "cancel" {
		t.Errorf("Suche zeigt Störung nicht: %+v", list)
	}

	// Liste enthält genau eine Störung
	resp, _ = http.Get(srv.URL + "/admin/disruptions")
	var active []disruptionEvent
	json.NewDecoder(resp.Body).Decode(&active)
	resp.Body.Close()
	if len(active) != 1 || active[0].ConnectionID != testConnID {
		t.Errorf("Störungsliste = %+v", active)
	}

	// Aufheben
	code, ev = doRequest(t, "DELETE", srv.URL+"/admin/disruption/"+testConnID, "")
	if code != http.StatusOK || ev["type"] != "resolved" {
		t.Errorf("DELETE: status %d, body %v", code, ev)
	}
	if s, _ := connectionStatus(testConnID); s != "ok" {
		t.Errorf("Status nach Aufheben = %s, want ok", s)
	}
	if code, _ := doRequest(t, "DELETE", srv.URL+"/admin/disruption/"+testConnID, ""); code != http.StatusNotFound {
		t.Errorf("zweites DELETE: status %d, want 404", code)
	}
	if code, _ := doRequest(t, "DELETE", srv.URL+"/admin/disruption/gibt-es-nicht", ""); code != http.StatusBadRequest {
		t.Errorf("DELETE unbekannt: status %d, want 400", code)
	}
}

func TestSSE(t *testing.T) {
	resetDisruptions()
	oldPing := pingInterval
	pingInterval = 50 * time.Millisecond
	defer func() { pingInterval = oldPing }()

	srv := httptest.NewServer(newMux())
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/events", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("Content-Type = %q", ct)
	}

	// Zeilen in einem eigenen Goroutine lesen
	lines := make(chan string, 100)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	waitFor := func(prefix string) string {
		t.Helper()
		timeout := time.After(2 * time.Second)
		for {
			select {
			case l, ok := <-lines:
				if !ok {
					t.Fatalf("Stream beendet, %q nicht gefunden", prefix)
				}
				if strings.HasPrefix(l, prefix) {
					return l
				}
			case <-timeout:
				t.Fatalf("Timeout beim Warten auf %q", prefix)
			}
		}
	}

	waitFor(": verbunden") // Client ist jetzt registriert
	waitFor(": ping")      // Keep-alive kommt

	doRequest(t, "POST", srv.URL+"/admin/disruption", `{"connectionId": "`+testConnID+`", "type": "delay", "delayMinutes": 10}`)
	waitFor("event: disruption")
	var ev disruptionEvent
	json.Unmarshal([]byte(strings.TrimPrefix(waitFor("data: "), "data: ")), &ev)
	want := disruptionEvent{ConnectionID: testConnID, Type: "delay", DelayMinutes: 10, From: "Wien Hbf", To: "Linz Hbf", Departure: "07:30", Notify: true}
	if ev != want {
		t.Errorf("Event = %+v, want %+v", ev, want)
	}

	doRequest(t, "DELETE", srv.URL+"/admin/disruption/"+testConnID, "")
	waitFor("event: disruption")
	json.Unmarshal([]byte(strings.TrimPrefix(waitFor("data: "), "data: ")), &ev)
	if ev.Type != "resolved" || ev.Notify {
		t.Errorf("Event nach Aufheben = %+v", ev)
	}

	// Aufzugsstörung: Event "elevator"
	resetElevators()
	defer resetElevators()
	doRequest(t, "POST", srv.URL+"/admin/elevator-outage", `{"stopId": "wien-meidling"}`)
	waitFor("event: elevator")
	var el elevatorEvent
	json.Unmarshal([]byte(strings.TrimPrefix(waitFor("data: "), "data: ")), &el)
	if el != (elevatorEvent{StopID: "wien-meidling", StopName: "Wien Meidling", Status: "out"}) {
		t.Errorf("elevator-Event = %+v", el)
	}
	// Erneutes Melden ändert nichts und sendet kein Event; Reparatur schon.
	doRequest(t, "POST", srv.URL+"/admin/elevator-outage", `{"stopId": "wien-meidling"}`)
	doRequest(t, "DELETE", srv.URL+"/admin/elevator-outage/wien-meidling", "")
	waitFor("event: elevator")
	json.Unmarshal([]byte(strings.TrimPrefix(waitFor("data: "), "data: ")), &el)
	if el.Status != "resolved" {
		t.Errorf("elevator-Event nach Reparatur = %+v (doppeltes 'out' gesendet?)", el)
	}

	// Nach dem Trennen wird der Client entfernt
	cancel()
	deadline := time.Now().Add(2 * time.Second)
	for events.count() != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("Client nicht entfernt, noch %d verbunden", events.count())
		}
		time.Sleep(10 * time.Millisecond)
	}
}
