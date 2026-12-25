package api

import "bytes"
func containsBytes(b []byte, s string) bool { return bytes.Contains(b, []byte(s)) }
func contains(b []byte, s string) bool { return bytes.Contains(b, []byte(s)) }
