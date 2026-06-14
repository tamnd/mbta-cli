package mbta

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const fakeRoutesJSON = `{"data":[{"id":"Red","type":"route","attributes":{"long_name":"Red Line","color":"DA291C","type":1}},{"id":"Green-B","type":"route","attributes":{"long_name":"Green Line B","color":"00843D","type":0}}]}`

const fakeStopsJSON = `{"data":[{"id":"place-pktrm","type":"stop","attributes":{"name":"Park Street","municipality":"Boston","latitude":42.356395,"longitude":-71.062424}},{"id":"place-dwnxg","type":"stop","attributes":{"name":"Downtown Crossing","municipality":"Boston","latitude":42.355518,"longitude":-71.060225}}]}`

const fakePredictionsJSON = `{"data":[{"id":"pred-1","type":"prediction","attributes":{"departure_time":"2024-01-01T10:00:00-05:00","status":"On Time","direction_id":0},"relationships":{"stop":{"data":{"id":"place-pktrm","type":"stop"}}}}],"included":[{"id":"place-pktrm","type":"stop","attributes":{"name":"Park Street"}}]}`

const fakeVehiclesJSON = `{"data":[{"id":"v-1234","type":"vehicle","attributes":{"label":"1234","current_status":"IN_TRANSIT_TO","latitude":42.356,"longitude":-71.062,"speed":15.5}}]}`

const fakeAlertsJSON = `{"data":[{"id":"alert-1","type":"alert","attributes":{"header":"Delays on Red Line","description":"Due to an earlier incident","effect":"DELAY","lifecycle":"NEW","severity_level":7}}]}`

func newTestClient(ts *httptest.Server) *Client {
	cfg := DefaultConfig()
	cfg.BaseURL = ts.URL
	cfg.Rate = 0
	return NewClient(cfg)
}

func TestRoutesParses(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, fakeRoutesJSON)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	routes, err := c.Routes(context.Background(), "0,1")
	if err != nil {
		t.Fatal(err)
	}
	if len(routes) != 2 {
		t.Fatalf("len(routes) = %d, want 2", len(routes))
	}
	if routes[0].ID != "Red" {
		t.Errorf("routes[0].ID = %q, want Red", routes[0].ID)
	}
	if routes[0].Name != "Red Line" {
		t.Errorf("routes[0].Name = %q, want Red Line", routes[0].Name)
	}
	if routes[0].TypeName != "Subway" {
		t.Errorf("routes[0].TypeName = %q, want Subway", routes[0].TypeName)
	}
	if routes[1].TypeName != "Light Rail" {
		t.Errorf("routes[1].TypeName = %q, want Light Rail", routes[1].TypeName)
	}
}

func TestRoutesSendsUserAgent(t *testing.T) {
	var gotUA string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		_, _ = fmt.Fprint(w, fakeRoutesJSON)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	_, err := c.Routes(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if gotUA == "" {
		t.Error("User-Agent header not sent")
	}
}

func TestStopsParses(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, fakeStopsJSON)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	stops, err := c.Stops(context.Background(), "Red", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(stops) != 2 {
		t.Fatalf("len(stops) = %d, want 2", len(stops))
	}
	if stops[0].Name != "Park Street" {
		t.Errorf("stops[0].Name = %q, want Park Street", stops[0].Name)
	}
	if stops[0].Municipality != "Boston" {
		t.Errorf("stops[0].Municipality = %q, want Boston", stops[0].Municipality)
	}
}

func TestPredictionsResolvesStopName(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, fakePredictionsJSON)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	preds, err := c.Predictions(context.Background(), "Red", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(preds) != 1 {
		t.Fatalf("len(preds) = %d, want 1", len(preds))
	}
	if preds[0].StopName != "Park Street" {
		t.Errorf("preds[0].StopName = %q, want Park Street", preds[0].StopName)
	}
	if !strings.Contains(preds[0].DepartureTime, "10:00") {
		t.Errorf("preds[0].DepartureTime = %q, want contains 10:00", preds[0].DepartureTime)
	}
}

func TestVehiclesParses(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, fakeVehiclesJSON)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	vehicles, err := c.Vehicles(context.Background(), "Red", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(vehicles) != 1 {
		t.Fatalf("len(vehicles) = %d, want 1", len(vehicles))
	}
	if vehicles[0].Label != "1234" {
		t.Errorf("vehicles[0].Label = %q, want 1234", vehicles[0].Label)
	}
	if vehicles[0].Speed != 15.5 {
		t.Errorf("vehicles[0].Speed = %f, want 15.5", vehicles[0].Speed)
	}
}

func TestAlertsParses(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, fakeAlertsJSON)
	}))
	defer ts.Close()

	c := newTestClient(ts)
	alerts, err := c.Alerts(context.Background(), "Red", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(alerts) != 1 {
		t.Fatalf("len(alerts) = %d, want 1", len(alerts))
	}
	if !strings.Contains(alerts[0].Header, "Red Line") {
		t.Errorf("alerts[0].Header = %q, want contains Red Line", alerts[0].Header)
	}
	if alerts[0].Effect != "DELAY" {
		t.Errorf("alerts[0].Effect = %q, want DELAY", alerts[0].Effect)
	}
}

func TestGetRetriesOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = fmt.Fprint(w, fakeRoutesJSON)
	}))
	defer srv.Close()

	cfg := DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 5
	c := NewClient(cfg)

	_, err := c.Routes(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
}
