package wordml

import (
	"bytes"
	"encoding/binary"
	"errors"

	"github.com/go-fast-docs/go-fast-core/inflate"
)

// errNotActiveMime: what a document's editdata.mso holds is not an
// ActiveMime container whose compressed stream could be found and read.
var errNotActiveMime = errors.New("wordml: editdata.mso is not an ActiveMime container that can be read")

// activeMimeTries bounds the places past the header tried as the start of
// the compressed stream, when the places the header gives are not.
const activeMimeTries = 16

// activeMime returns the compound file an ActiveMime container holds
// compressed: the VBA project of a WordprocessingML 2003 document
// (w:docSuppData/w:binData w:name="editdata.mso"), the same as the
// vbaProject.bin of a .docm. The container begins "ActiveMime"; the
// compressed stream (zlib) starts where its header says (the 16-bit
// number at 0x1E, plus 46), else at 0x32 or 0x22A, where Word writes it,
// else at a zlib header after the container's. limit bounds what it
// decompresses to; past it the error is inflate.ErrLimit.
func activeMime(data []byte, limit int64) ([]byte, error) {
	if !bytes.HasPrefix(data, []byte("ActiveMime")) || len(data) < 0x22 {
		return nil, errNotActiveMime
	}
	starts := []int{int(binary.LittleEndian.Uint16(data[0x1E:])) + 46, 0x32, 0x22A}
	for at, n := 0x22, 0; n < activeMimeTries; n++ {
		i := bytes.IndexByte(data[at:], 0x78)
		if i < 0 {
			break
		}
		starts = append(starts, at+i)
		at += i + 1
	}
	tried := map[int]bool{}
	for _, at := range starts {
		if at >= len(data) || tried[at] {
			continue
		}
		tried[at] = true
		out, err := inflate.Zlib(nil, data[at:], limit)
		switch {
		case err == nil && len(out) > 0:
			return out, nil
		case errors.Is(err, inflate.ErrLimit):
			return nil, err
		}
	}
	return nil, errNotActiveMime
}
