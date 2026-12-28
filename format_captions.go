package hushscript

import (
	"math"
	"strings"
)

// Caption limits (spec 6.2). Line length is counted in UTF-16 code units, as the app does.
const (
	maxCaptionLines = 2
	maxCueMs        = 7000
)

// cue is one subtitle cue; speakerName is empty when the cue carries no speaker prefix.
type cue struct {
	startMs     int
	endMs       int
	speakerName string
	text        string
}

// isJSSpace is JavaScript's whitespace (the set \s and String.prototype.trim use), which is not
// unicode.IsSpace: it lacks U+0085 and has U+FEFF.
func isJSSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xA0, 0x1680, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000, 0xFEFF:
		return true
	}
	return r >= 0x2000 && r <= 0x200A
}

// utf16Len is the length JavaScript reports for s.
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n++
		if r >= 0x10000 {
			n++
		}
	}
	return n
}

// roundHalfUp is Math.round for non-negative values.
func roundHalfUp(x float64) int {
	floor := math.Floor(x)
	if x-floor >= 0.5 {
		floor++
	}
	return int(floor)
}

// wrapIntoCues cuts text, spoken over spanMs, into cues of at most two lines, breaking where the script
// allows. Speech too slow for full cues gets shorter ones, so that a cue's share of the span stays
// within 7000 ms, but never below half a line. A word with no break in it keeps its own line, however
// long. Text without a word gives one empty cue.
func wrapIntoCues(text string, spanMs int) []string {
	words := strings.FieldsFunc(text, isJSSpace)
	if len(words) == 0 {
		return []string{""}
	}
	t := newCaptionText(words)
	total := len(words) - 1
	for _, word := range words {
		total += utf16Len(word)
	}
	halfLine := (t.lineChars + 1) / 2
	cueChars := math.MaxInt
	if spanMs > maxCueMs {
		cueChars = max(halfLine, int(int64(total)*maxCueMs/int64(spanMs)))
	}

	var cues []string
	for from := 0; from < len(t.cp); {
		var lines []string
		used := 0
		for len(lines) < maxCaptionLines && from < len(t.cp) {
			left := cueChars - used
			if len(lines) > 0 {
				left-- // the space that replaces the line break
			}
			end := t.lineEnd(from, left)
			line := t.render(from, end)
			length := utf16Len(line)
			if len(lines) > 0 {
				if length > left || (left < halfLine && end < len(t.cp)) {
					break
				}
				used++
			}
			lines = append(lines, line)
			used += length
			from = end
		}
		cues = append(cues, strings.Join(lines, "\n"))
	}
	return cues
}

// utteranceCues is one cue per utterance (captions off).
func utteranceCues(utterances []Utterance) []cue {
	cues := make([]cue, len(utterances))
	for i, u := range utterances {
		cues[i] = cue{startMs: u.StartMs, endMs: u.EndMs, speakerName: u.SpeakerName, text: u.Text}
	}
	return cues
}

// segmentCaptions re-cuts utterances into readable cues: lines of the script's length, two lines to a
// cue, the utterance span split by character share, and every cue, the last of an utterance included,
// capped at 7000 ms. Cue positions come from the cumulative character share, so the cap
// never shifts a later cue.
func segmentCaptions(utterances []Utterance) []cue {
	var out []cue
	for _, u := range utterances {
		span := max(0, u.EndMs-u.StartMs)
		chunks := wrapIntoCues(u.Text, span)
		total := 0
		for _, chunk := range chunks {
			total += utf16Len(chunk)
		}
		if total == 0 {
			total = 1
		}
		share := func(chars int) int { return roundHalfUp(float64(span*chars) / float64(total)) }
		acc := 0
		for i, text := range chunks {
			startMs := u.StartMs + share(acc)
			acc += max(1, utf16Len(text))
			endMs := u.EndMs
			if i != len(chunks)-1 {
				endMs = u.StartMs + share(acc)
			}
			if endMs-startMs > maxCueMs {
				endMs = startMs + maxCueMs
			}
			endMs = max(endMs, startMs)
			out = append(out, cue{startMs: startMs, endMs: endMs, speakerName: u.SpeakerName, text: text})
		}
	}
	return out
}
