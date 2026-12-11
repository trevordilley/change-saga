package requirements

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/twentyideas/changesaga/internal/currentrecord"
)

// DecodeInventoryJSON enforces the closed, bounded technical-record contract.
// Duplicate keys must not let two readers disagree about a pin or code digest.
func DecodeInventoryJSON(data []byte, value any) error {
	if len(data) > MaxRecordBytes {
		return fmt.Errorf("technical record exceeds one MiB")
	}
	if err := currentrecord.CheckStrictJSON(data); err != nil {
		var duplicate currentrecord.DuplicateKeyError
		if errors.As(err, &duplicate) {
			return fmt.Errorf("duplicate JSON key %q", duplicate.Key)
		}
		if errors.Is(err, currentrecord.ErrNotOneValue) {
			return fmt.Errorf("technical record must contain exactly one JSON value")
		}
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	return decoder.Decode(value)
}

func readInventoryJSON(path string, value any) error {
	// The regular-file/symlink and size checks remain the common loader's.
	if err := readStrictJSON(path, value); err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return DecodeInventoryJSON(data, value)
}
