// Package hints reads the hint file: a JSON object that maps "<mount>/<path>" to a text. lazybao
// prints the text under each written path when it quits. It never runs the text.
package hints

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// Load reads the hint file name. An error gives the file name and, for a file that is not valid,
// the position. It never holds text from the file.
func Load(name string) (map[string]string, error) {
	data, err := os.ReadFile(name) //nolint:gosec // G304: the user names the hint file.
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("cannot read the hint file %q: it does not exist", name)
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read the hint file %q", name)
	}
	var h map[string]string
	err = json.Unmarshal(data, &h)
	var se *json.SyntaxError
	var te *json.UnmarshalTypeError
	switch {
	case errors.As(err, &se):
		line, col := position(data, se.Offset)
		return nil, fmt.Errorf("the hint file %q is not valid JSON: line %d, column %d", name, line, col)
	case errors.As(err, &te):
		line, col := position(data, te.Offset)
		return nil, fmt.Errorf("the hint file %q is not valid: line %d, column %d: it must be an object with a text for each path", name, line, col)
	case err != nil:
		return nil, fmt.Errorf("the hint file %q is not valid", name)
	case h == nil:
		// The JSON null.
		return nil, fmt.Errorf("the hint file %q is not valid: it must be an object with a text for each path", name)
	}
	return h, nil
}

// position gives the line and the column, both from 1, of the byte at offset in data. An offset
// from encoding/json points just after the byte that failed.
func position(data []byte, offset int64) (line, col int) {
	if len(data) == 0 {
		return 1, 1
	}
	offset = min(max(offset, 1), int64(len(data)))
	before := data[:offset-1]
	line = bytes.Count(before, []byte("\n")) + 1
	col = len(before) - bytes.LastIndexByte(before, '\n')
	return line, col
}
