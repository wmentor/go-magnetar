package srt

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
)

type Codec struct{}

var timecodeLine = regexp.MustCompile("^\\d{2}:\\d{2}:\\d{2},\\d{3}\\s+-->\\s+\\d{2}:\\d{2}:\\d{2},\\d{3}(?:\\s+.*)?$")

func (c *Codec) ReadFile(filename string) (string, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return "", fmt.Errorf("unable to parse file %s: %w", filename, err)
	}

	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	content, err := parse(string(data))
	if err != nil {
		return "", fmt.Errorf("unable to parse file %s: %w", filename, err)
	}

	return content, nil
}

func parse(content string) (string, error) {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(content, "\n")
	cues := make([]string, 0)

	for i := 0; i < len(lines); {
		for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
			i++
		}
		if i == len(lines) {
			break
		}

		start := i
		for i < len(lines) && strings.TrimSpace(lines[i]) != "" {
			i++
		}
		cue := lines[start:i]

		timecodeIndex := -1
		if isTimecode(cue[0]) {
			timecodeIndex = 0
		} else if len(cue) > 1 && isTimecode(cue[1]) {
			// The index is optional, and some files contain nonnumeric cue indices.
			timecodeIndex = 1
		}
		if timecodeIndex < 0 {
			return "", errors.New("invalid SRT cue: missing or malformed timecode")
		}

		textLines := cue[timecodeIndex+1:]
		if len(textLines) == 0 {
			return "", errors.New("invalid SRT cue: missing subtitle text")
		}
		cueText := strings.Join(textLines, "\n")
		if strings.TrimSpace(cueText) == "" {
			return "", errors.New("invalid SRT cue: missing subtitle text")
		}
		cues = append(cues, cueText)
	}

	return strings.Join(cues, "\n\n"), nil
}

func isTimecode(line string) bool {
	return timecodeLine.MatchString(strings.TrimSpace(line))
}
