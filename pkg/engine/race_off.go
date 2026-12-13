//go:build !race

package engine

// RaceDetectorEnabled indicates whether the Go -race detector is compiled into the binary.
const RaceDetectorEnabled = false
