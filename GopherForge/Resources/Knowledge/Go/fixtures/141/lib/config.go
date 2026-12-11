package lib

import "fmt"

// Config is exported; retries is not, so only package lib can touch it.
type Config struct {
	Name    string
	retries int
}

// SetRetries is the exported way to change retries.
func (c *Config) SetRetries(n int) { c.retries = n }

// String shows the unexported state through an exported method.
func (c Config) String() string { return fmt.Sprintf("%s retries=%d", c.Name, c.retries) }
