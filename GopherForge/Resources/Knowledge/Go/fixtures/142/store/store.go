package store

import "knowledge.example/c142/store/internal/codec"

// Save is the public API; it is free to use its own internal package.
func Save(s string) string { return codec.Encode(s) }
