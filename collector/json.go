package collector

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"
)

// JSONWriter is a DBConfig that writes each record as one line of JSON,
// instead of using a database.  The field names match the database
// columns.
type JSONWriter struct {
	mu sync.Mutex
	w  io.Writer
}

// NewJSONWriter creates a JSONWriter that writes to w.
func NewJSONWriter(w io.Writer) *JSONWriter {
	return &JSONWriter{w: w}
}

// Connect does nothing; there's nothing to connect to.
func (j *JSONWriter) Connect(ctx context.Context) error {
	return nil
}

// Write writes one line for each record.  Lines from concurrent calls
// are never mixed together.
func (j *JSONWriter) Write(ctx context.Context, records []NelRecord) error {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false) // Keep '&' in URLs readable.
	for _, r := range records {
		if err := enc.Encode(r); err != nil {
			dbMarshalErrors.Inc()
			return fmt.Errorf("unable to marshal record: %w", err)
		}
	}

	j.mu.Lock()
	defer j.mu.Unlock()
	if _, err := j.w.Write(b.Bytes()); err != nil {
		dbErrors.Inc()
		return fmt.Errorf("unable to write records: %w", err)
	}
	insertedRows.Add(float64(len(records)))
	return nil
}
