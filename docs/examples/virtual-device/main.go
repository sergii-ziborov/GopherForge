package main

import (
	"bytes"
	_ "embed"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

//go:embed device-scenario.json
var fallback string

func writeCSV(w io.Writer, states []State) error {
	out := csv.NewWriter(w)
	if err := out.Write([]string{"ms", "button", "debounced_button", "led", "adc", "temp_c", "humidity_pct", "lux", "bus"}); err != nil {
		return err
	}
	for _, f := range states {
		row := []string{
			strconv.Itoa(f.Millis), strconv.FormatBool(f.Button), strconv.FormatBool(f.DebouncedButton), strconv.FormatBool(f.LED),
			strconv.Itoa(f.Analog), strconv.FormatFloat(f.TempC, 'f', 2, 64), strconv.FormatFloat(f.Humidity, 'f', 2, 64), strconv.Itoa(f.Light), f.BusStatus,
		}
		if err := out.Write(row); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

func run(args []string, output io.Writer) error {
	var input io.Reader = strings.NewReader(fallback)
	if len(args) > 0 {
		file, err := os.Open(args[0])
		if err != nil {
			return err
		}
		defer file.Close()
		input = file
	}
	scenario, err := ReadScenario(input)
	if err != nil {
		return err
	}
	return writeCSV(output, Replay(scenario))
}

func main() {
	var csv bytes.Buffer
	err := run(os.Args[1:], &csv)
	if err == nil {
		err = os.WriteFile("virtual-device.csv", csv.Bytes(), 0o600)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Saved virtual-device.csv")
}
