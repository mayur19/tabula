package load

import (
	"io"

	"tabula/internal/model"
	"tabula/internal/notimpl"
)

// WriteNative writes a table in Tabula's binary segment format (SPEC §3.7).
func WriteNative(w io.Writer, t *model.Table) error {
	return notimpl.New("T-112", "native table format writer")
}

// ReadNative reads a table written by WriteNative.
func ReadNative(r io.Reader) (*model.Table, error) {
	return nil, notimpl.New("T-113", "native table format reader")
}

// SaveSnapshot writes a whole model, including encodings and dictionaries,
// so it can be reopened without re-encoding (SPEC §3.8).
func SaveSnapshot(w io.Writer, m *model.Model) error {
	return notimpl.New("T-114", "model snapshots")
}
