package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

const (
	maxScenarioBytes = 32 << 10
	maxSamples       = 256
	debounceMS       = 30
)

// Scenario is the finite input to a run. All times come from a virtual clock.
type Scenario struct {
	Version int      `json:"version"`
	Samples []Sample `json:"samples"`
}

type Sample struct {
	Millis     int     `json:"ms"`
	Button     bool    `json:"button"`
	Analog     int     `json:"adc"`
	TempC      float64 `json:"tempC"`
	Humidity   float64 `json:"humidityPct"`
	Light      int     `json:"lux"`
	FrameError bool    `json:"frameError,omitempty"`
}

type State struct {
	Sample
	LED             bool   `json:"led"`
	DebouncedButton bool   `json:"debouncedButton"`
	BusStatus       string `json:"bus"`
}

func ReadScenario(r io.Reader) (Scenario, error) {
	var scenario Scenario
	data, err := io.ReadAll(io.LimitReader(r, maxScenarioBytes+1))
	if err != nil {
		return scenario, err
	}
	if len(data) > maxScenarioBytes {
		return scenario, errors.New("scenario exceeds 32 KiB")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&scenario); err != nil {
		return scenario, err
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return scenario, errors.New("scenario must contain one JSON document")
	}
	if scenario.Version != 1 || len(scenario.Samples) == 0 || len(scenario.Samples) > maxSamples {
		return scenario, errors.New("version 1 needs 1–256 samples")
	}
	last := -1
	for i, s := range scenario.Samples {
		if s.Millis <= last || s.Millis > 60_000 || s.Analog < 0 || s.Analog > 1023 ||
			s.TempC < -40 || s.TempC > 125 || s.Humidity < 0 || s.Humidity > 100 || s.Light < 0 || s.Light > 10_000 {
			return scenario, fmt.Errorf("invalid time or measurement at sample %d", i+1)
		}
		last = s.Millis
	}
	return scenario, nil
}

// Replay models GPIO, an ADC, and an I²C sensor bus without a hardware clock.
// Invalid frames leave the last successfully read sensor values in place.
func Replay(s Scenario) []State {
	states := make([]State, 0, len(s.Samples))
	var stable, lastRaw, led bool
	var lastChange int
	var temperature, humidity float64
	var light int
	for _, sample := range s.Samples {
		if sample.Button != lastRaw {
			lastRaw, lastChange = sample.Button, sample.Millis
		}
		if stable != lastRaw && sample.Millis-lastChange >= debounceMS {
			stable = lastRaw
			if stable {
				led = !led
			}
		}
		bus := "i2c-ok"
		if sample.FrameError {
			bus = "i2c-frame-error"
			sample.TempC, sample.Humidity, sample.Light = temperature, humidity, light
		} else {
			temperature, humidity, light = sample.TempC, sample.Humidity, sample.Light
		}
		states = append(states, State{Sample: sample, LED: led, DebouncedButton: stable, BusStatus: bus})
	}
	return states
}
