//go:build race

package highlight

// raceEnabled is set when the race detector, which slows tokenising many
// times over, is on.
const raceEnabled = true
