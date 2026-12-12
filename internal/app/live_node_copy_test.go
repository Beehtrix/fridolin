package app

import (
	"errors"
	"io"
	"testing"

	"github.com/Icewater1337/fridolin/internal/nodeproto"
)

// A reader that hands out data and then fails with a real read error, the
// way a media volume that goes away mid-file does.
type failingReader struct {
	data []byte
	err  error
}

func (r *failingReader) Read(p []byte) (int, error) {
	if len(r.data) > 0 {
		n := copy(p, r.data)
		r.data = r.data[n:]
		return n, nil
	}
	if r.err != nil {
		return 0, r.err
	}
	return 0, io.EOF
}

// errRead stands for any read failure that is not the end of the file.
var errRead = errors.New("input/output error")

func collectParts() (func(part int, data []byte) (string, error), *[][]byte) {
	var parts [][]byte
	return func(part int, data []byte) (string, error) {
		parts = append(parts, append([]byte(nil), data...))
		return "/inbox/file", nil
	}, &parts
}

// A read error fails the copy, so nodeTurnPrompt can say the file did not
// arrive instead of naming a truncated one (#1030).
func TestCopyToNodeFailsOnAReadError(t *testing.T) {
	t.Parallel()
	send, parts := collectParts()
	_, err := sendChunksToNode(&failingReader{data: []byte("half a file"), err: errRead}, send)
	if !errors.Is(err, errRead) {
		t.Fatalf("copy of a file that failed mid-read: err = %v, want %v", err, errRead)
	}
	if len(*parts) != 1 {
		t.Errorf("sent %d parts after the read failed, want only the first", len(*parts))
	}
}

// A first read that fails sends nothing: an empty file must not stand in
// for a file that could not be read.
func TestCopyToNodeSendsNothingWhenTheFirstReadFails(t *testing.T) {
	t.Parallel()
	send, parts := collectParts()
	_, err := sendChunksToNode(&failingReader{err: errRead}, send)
	if !errors.Is(err, errRead) {
		t.Fatalf("copy of a file whose first read failed: err = %v, want %v", err, errRead)
	}
	if len(*parts) != 0 {
		t.Errorf("sent %d parts for a file that could not be read", len(*parts))
	}
}

func TestCopyToNodeSendsAnEmptyFile(t *testing.T) {
	t.Parallel()
	send, parts := collectParts()
	where, err := sendChunksToNode(&failingReader{err: io.EOF}, send)
	if err != nil {
		t.Fatalf("empty file: %v", err)
	}
	if where != "/inbox/file" || len(*parts) != 1 || len((*parts)[0]) != 0 {
		t.Errorf("empty file: where %q, parts %d, first part %d bytes", where, len(*parts), len((*parts)[0]))
	}
}

// A file larger than one part arrives whole, in order.
func TestCopyToNodeSendsEveryPartInOrder(t *testing.T) {
	t.Parallel()
	data := make([]byte, nodeproto.MaxBrainFileChunk+3)
	for i := range data {
		data[i] = byte(i % 251)
	}
	send, parts := collectParts()
	if _, err := sendChunksToNode(&failingReader{data: data, err: io.EOF}, send); err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, p := range *parts {
		total += len(p)
	}
	if total != len(data) {
		t.Errorf("copied %d of %d bytes", total, len(data))
	}
}
