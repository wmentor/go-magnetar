package srt

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

type Codec struct{}

var (
	errInvalidSRT = errors.New("invalid SRT cue")
	badTimecode   = regexp.MustCompile(`^\s*\d+:\d+.*-->`)
	timecodeLine  = regexp.MustCompile(`^\d{2}:\d{2}:\d{2},\d{3}\s+-->\s+\d{2}:\d{2}:\d{2},\d{3}(\s+.*)?$`)
)

func (c *Codec) ReadFile(filename string) (string, error) {
	file, err := os.Open(filename)
	if err != nil {
		return "", fmt.Errorf("unable to read file %s: %w", filename, err)
	}
	defer file.Close()

	reader, err := skipBOM(file)
	if err != nil {
		return "", fmt.Errorf("unable to read file %s: %w", filename, err)
	}

	content, err := parse(reader)
	if err != nil {
		if errors.Is(err, errInvalidSRT) {
			return "", fmt.Errorf("unable to parse file %s: %w", filename, err)
		}
		return "", fmt.Errorf("unable to read file %s: %w", filename, err)
	}

	return content, nil
}

// skipBOM wraps r in a buffered reader and consumes a leading UTF-8 BOM.
func skipBOM(r io.Reader) (io.Reader, error) {
	br := bufio.NewReader(r)
	r1, _, err := br.ReadRune()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return br, nil
		}
		return nil, err
	}

	if r1 != '\uFEFF' {
		if err := br.UnreadRune(); err != nil {
			return nil, err
		}
	}

	return br, nil
}

func parse(r io.Reader) (string, error) {
	reader := bufio.NewReader(r)
	var output strings.Builder
	var cue []string
	inCue := false
	sawInput := false

	finishCue := func(hasNextCue bool) error {
		end := len(cue)
		trailingBlankLines := 0
		for end > 0 && isBlank(cue[end-1]) {
			end--
			trailingBlankLines++
		}

		// A cue index is immediately before its timestamp and follows the blank
		// separator. Requiring that separator preserves numeric subtitle text
		// when a cue without an index follows it directly.
		if hasNextCue && trailingBlankLines == 0 && end > 1 && isBlank(cue[end-2]) {
			end--
		}
		for end > 0 && isBlank(cue[end-1]) {
			end--
		}

		text := strings.Join(cue[:end], "\n")
		if strings.TrimSpace(text) == "" {
			return fmt.Errorf("%w: missing subtitle text", errInvalidSRT)
		}
		if output.Len() > 0 {
			output.WriteString("\n\n")
		}
		output.WriteString(text)
		return nil
	}

	for {
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		if line != "" {
			line = strings.TrimSuffix(line, "\n")
			line = strings.TrimSuffix(line, "\r")
			if strings.TrimSpace(line) != "" {
				sawInput = true
			}

			if isTimecode(line) {
				if inCue {
					if err := finishCue(true); err != nil {
						return "", err
					}
				}
				cue = cue[:0]
				inCue = true
			} else if badTimecode.MatchString(line) {
				return "", fmt.Errorf("%w: malformed timecode %q", errInvalidSRT, line)
			} else if inCue {
				cue = append(cue, line)
			}
		}

		if errors.Is(err, io.EOF) {
			break
		}
	}

	if inCue {
		if err := finishCue(false); err != nil {
			return "", err
		}
	} else if sawInput {
		return "", fmt.Errorf("%w: missing or malformed timecode", errInvalidSRT)
	}

	return output.String(), nil
}

func isTimecode(line string) bool {
	return timecodeLine.MatchString(strings.TrimSpace(line))
}

func isBlank(line string) bool {
	return strings.TrimSpace(line) == ""
}
