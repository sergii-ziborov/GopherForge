# Virtual Device Lab

Run `go run .` to evaluate the bundled `device-scenario.json` and write `virtual-device.csv`. Pass a JSON file as the only argument to use another scenario. Run `go test ./...` to check bounce, an invalid sensor frame and malformed scenarios. The web demo opens the same editable files. Run there to scrub the board state, or edit `device-scenario.json` and run again.

The model accepts up to 256 samples in 32 KiB. `ms` is elapsed model time in milliseconds. The button becomes stable after 30 ms, and each debounced press toggles the LED. `adc` is a raw 10-bit integer. Temperature uses Celsius, humidity uses percent and light uses lux. `frameError` simulates one invalid I²C sample. The CSV reports the bus error and holds prior sensor values. These counts, thresholds and events are fixed fixtures for this exercise.

See the official [TinyGo machine package](https://tinygo.org/docs/reference/machine/) for targets with physical peripherals. This project uses the standard Go toolchain and opens no hardware connection.

`go test -run TestBrokerReconnectDuplicateExpiryAndBounds -v` exercises an in-process delivery model with exact-topic permissions, bounded queues, retained samples, session expiry and redelivery before acknowledgment. The fixture supplies the model clock. It has no network transport. See the [MQTT 5.0 standard](https://docs.oasis-open.org/mqtt/mqtt/v5.0/mqtt-v5.0.html) for the full protocol.

`go test ./...` from the `sqlite-spool` subdirectory runs a native SQLite exercise. The test fills the spool, reopens the database, retries a saved event, rejects a conflicting payload and retires expired or acknowledged events. Add a fixture with an event that arrives out of timestamp order and check the ordered pending batch.
