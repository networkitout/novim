//go:build race

package ui

// raceEnabled is set when the race detector, which slows drawing many
// times over, is on.
const raceEnabled = true
