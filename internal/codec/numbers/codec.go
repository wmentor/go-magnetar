package numbers

import (
	"fmt"

	"github.com/wmentor/iwaread"
)

type Codec struct{}

func (c *Codec) ReadFile(filename string) (string, error) {
	content, err := iwaread.ReadNumbers(filename)
	if err != nil {
		return "", fmt.Errorf("read file %q error: %w", filename, err)
	}
	return content, nil
}
