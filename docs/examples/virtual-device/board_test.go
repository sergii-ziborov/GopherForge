package main

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVirtualBoardDebouncesAndRetainsLastGoodReading(t *testing.T) {
	fixture := `{"version":1,"samples":[{"ms":0,"tempC":19.5,"humidityPct":50,"lux":100},{"ms":1,"button":true},{"ms":8},{"ms":16,"button":true},{"ms":45,"button":true,"adc":808,"tempC":22,"humidityPct":54,"lux":1000},{"ms":46,"button":true,"adc":809,"tempC":20,"humidityPct":55,"lux":1100},{"ms":48,"button":true,"frameError":true},{"ms":50},{"ms":80},{"ms":81,"button":true},{"ms":111,"button":true}]}`
	s, err := ReadScenario(strings.NewReader(fixture))
	if err != nil {
		t.Fatal(err)
	}
	trace := Replay(s)
	if trace[4].LED || !trace[5].LED || !trace[6].LED || trace[10].LED {
		t.Fatalf("unexpected LED states: %+v", trace)
	}
	if e := trace[6]; e.TempC != 20 || e.Light != 1100 || e.Humidity != 55 || e.BusStatus != "i2c-frame-error" {
		t.Fatalf("invalid I²C frame changed last good reading: %+v", e)
	}
}

func TestInvalidScenarioFailsBeforeAnyCSVIsWritten(t *testing.T) {
	for _, input := range []string{
		`{"version":2,"samples":[{"ms":0}]}`,
		`{"version":1,"samples":[{"ms":0},{"ms":0}]}`,
		`{"version":1,"samples":[{"ms":0,"humidityPct":103}]}`,
		`{"version":1,"samples":[{"ms":0}]} {}`,
		strings.Repeat(" ", maxScenarioBytes+1),
	} {
		path := filepath.Join(t.TempDir(), "device.json")
		if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
			t.Fatal(err)
		}
		var output strings.Builder
		if err := run([]string{path}, &output); err == nil || output.Len() != 0 {
			t.Fatalf("accepted invalid scenario: %v, %q", err, output.String())
		}
	}
}

func TestFixtureProducesDeterministicCSV(t *testing.T) {
	fixture := `{"version":1,"samples":[{"ms":0,"tempC":21},{"ms":12,"button":true,"tempC":22},{"ms":42,"button":true,"frameError":true}]}`
	path := filepath.Join(t.TempDir(), "known.json")
	if err := os.WriteFile(path, []byte(fixture), 0o600); err != nil {
		t.Fatal(err)
	}
	var a, b strings.Builder
	if err := run([]string{path}, &a); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{path}, &b); err != nil || a.String() != b.String() {
		t.Fatalf("fixture produced different output: %v", err)
	}
	rows, err := csv.NewReader(strings.NewReader(a.String())).ReadAll()
	if err != nil || len(rows) != 4 || rows[0][3] != "led" || rows[3][3] != "true" || rows[3][8] != "i2c-frame-error" {
		t.Fatalf("unexpected board trace %v (%v)", rows, err)
	}
}
