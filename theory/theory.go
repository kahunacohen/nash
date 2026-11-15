// Package theory spells scales and diatonic chords for the cheat sheets. It is pure: no I/O.
package theory

import "fmt"

// Mode is major or natural minor.
type Mode string

const (
	Major Mode = "major"
	Minor Mode = "minor"
)

// Steps are the whole (W) and half (H) steps between the scale degrees, 1→2 … 7→8.
var Steps = map[Mode][]string{
	Major: {"W", "W", "H", "W", "W", "W", "H"},
	Minor: {"W", "H", "W", "W", "H", "W", "W"},
}

// HarmonicMinorSteps raise the 7th degree of natural minor, which makes the 5 chord major
// (and dominant 7th).
var HarmonicMinorSteps = []string{"W", "H", "W", "W", "H", "W+H", "H"}

// Degree chord qualities in Nashville notation, as nash writes them (see the chord grammar).
var Degrees = map[Mode][]string{
	Major: {"1", "2-", "3-", "4", "5", "6-", "7o"},
	Minor: {"1-", "2o", "3", "4-", "5-", "6", "7"},
}

// Keys are the 12 keys of each mode, in the spelling used in practice, ordered by the
// circle of fifths.
var Keys = map[Mode][]string{
	Major: {"C", "G", "D", "A", "E", "B", "F#", "Db", "Ab", "Eb", "Bb", "F"},
	Minor: {"A", "E", "B", "F#", "C#", "G#", "Eb", "Bb", "F", "C", "G", "D"},
}

var intervals = map[Mode][]int{
	Major: {0, 2, 4, 5, 7, 9, 11},
	Minor: {0, 2, 3, 5, 7, 8, 10},
}

// chord suffix for each degree's triad, in letter-chord form.
var suffixes = map[Mode][]string{
	Major: {"", "m", "m", "", "", "m", "°"},
	Minor: {"m", "°", "", "m", "m", "", ""},
}

var letters = "CDEFGAB"
var naturalPC = map[byte]int{'C': 0, 'D': 2, 'E': 4, 'F': 5, 'G': 7, 'A': 9, 'B': 11}

// Scale spells the 7 notes of tonic's scale, one letter per degree: Scale("Eb", Minor) is
// Eb F Gb Ab Bb Cb Db.
func Scale(tonic string, m Mode) ([]string, error) {
	if tonic == "" {
		return nil, fmt.Errorf("empty tonic")
	}
	pc, ok := naturalPC[tonic[0]]
	if !ok {
		return nil, fmt.Errorf("tonic %q: not a note", tonic)
	}
	pc += accidentalOffset(tonic[1:])
	start := indexOf(letters, tonic[0])
	out := make([]string, 7)
	for i, iv := range intervals[m] {
		l := letters[(start+i)%7]
		diff := ((pc+iv)-naturalPC[l]+12+6)%12 - 6 // -6..5: how far the note is from the natural letter
		out[i] = string(l) + accidentalName(diff)
	}
	return out, nil
}

// Chords returns the letter-chord triads on degrees 1-7 of the key: Chords("B", Minor) is
// Bm C#° D Em F#m G A.
func Chords(tonic string, m Mode) ([]string, error) {
	notes, err := Scale(tonic, m)
	if err != nil {
		return nil, err
	}
	out := make([]string, 7)
	for i, n := range notes {
		out[i] = n + suffixes[m][i]
	}
	return out, nil
}

// HarmonicFive is the dominant 7th chord on degree 5 of a minor key (from harmonic minor):
// HarmonicFive("B") is F#7.
func HarmonicFive(tonic string) (string, error) {
	notes, err := Scale(tonic, Minor)
	if err != nil {
		return "", err
	}
	return notes[4] + "7", nil
}

func accidentalOffset(s string) int {
	n := 0
	for _, c := range s {
		switch c {
		case '#':
			n++
		case 'b':
			n--
		}
	}
	return n
}

func accidentalName(n int) string {
	switch n {
	case 1:
		return "#"
	case 2:
		return "##"
	case -1:
		return "b"
	case -2:
		return "bb"
	}
	return ""
}

func indexOf(s string, b byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return i
		}
	}
	return 0
}

// HarmonicMinor spells the harmonic minor scale: natural minor with the 7th raised a half
// step (A: A B C D E F G#).
func HarmonicMinor(tonic string) ([]string, error) {
	notes, err := Scale(tonic, Minor)
	if err != nil {
		return nil, err
	}
	seventh := notes[6]
	switch {
	case len(seventh) > 1 && seventh[len(seventh)-1] == 'b':
		notes[6] = seventh[:len(seventh)-1]
	default:
		notes[6] = seventh + "#"
	}
	return notes, nil
}
