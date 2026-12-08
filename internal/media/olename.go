package media

import (
	"encoding/binary"
	"io"
	"path"
	"strings"

	"github.com/go-fast-docs/go-fast-core/cfb"
	"github.com/go-fast-docs/go-fast-core/oleobject"
)

// With no child extractor, an OLE object is named and typed, and its file
// measured, but not read: that needs the compound file's header and
// directory, the first bytes of its "\x01Ole" stream and, for a packaged
// file, the packager's header, which are a few kilobytes of an object of
// hundreds. The object's part is decompressed only as far as those are,
// through lazyAt. What it gives is what unwrap gives for the whole object;
// where it cannot be sure of that (a read that fails, a compound file
// that does not open, a packager's header past what was read), the object
// is read whole and unwrapped as a child extractor would have it.

// lazyAt is an io.ReaderAt over a part that is decompressed only as far
// as it is read.
type lazyAt struct {
	r   io.Reader
	buf []byte
	err error // the error that stopped the reading; io.EOF at its end
}

// fill decompresses the part up to n bytes, or to its end.
func (l *lazyAt) fill(n int64) {
	for int64(len(l.buf)) < n && l.err == nil {
		if len(l.buf) == cap(l.buf) {
			grown := make([]byte, len(l.buf), len(l.buf)+max(32<<10, len(l.buf)))
			copy(grown, l.buf)
			l.buf = grown
		}
		k, err := l.r.Read(l.buf[len(l.buf):cap(l.buf)])
		l.buf = l.buf[:len(l.buf)+k]
		if err != nil {
			l.err = err
		}
	}
}

func (l *lazyAt) ReadAt(p []byte, off int64) (int, error) {
	l.fill(off + int64(len(p)))
	if off >= int64(len(l.buf)) {
		return 0, l.end()
	}
	n := copy(p, l.buf[off:])
	if n < len(p) {
		return n, l.end()
	}
	return n, nil
}

func (l *lazyAt) end() error {
	if l.err == nil || l.err == io.EOF {
		return io.EOF
	}
	return l.err
}

// failed reports whether a read of the part failed, as io.ReadAll would
// say: an error other than its end.
func (l *lazyAt) failed() bool { return l.err != nil && l.err != io.EOF }

// all reads the rest of the part and returns all of it, with the error
// that stopped the reading, as io.ReadAll gives them.
func (l *lazyAt) all() ([]byte, error) {
	l.fill(1 << 62)
	if l.failed() {
		return l.buf, l.err
	}
	return l.buf, nil
}

// nameObject is unwrap for an object read through l, whose part says it
// is total bytes, with nobody to read the file it holds: the name, media
// type and size of the file, or that it is an equation. limit gives,
// for what has been read of the part, what unwrap's limit would be had
// the whole part been read. ok is false where the whole object must be
// read to know.
func nameObject(l *lazyAt, name, mime string, total int64, limit func(read int64) int64) (string, string, int64, bool, bool) {
	var head [8]byte
	if n, _ := l.ReadAt(head[:], 0); n < 8 || [8]byte(cfbSignature) != head {
		return "", "", 0, false, false
	}
	f, err := cfb.Open(l, total)
	if err != nil || l.failed() {
		return "", "", 0, false, false
	}
	label := strings.TrimSuffix(name, path.Ext(name))
	o := oleobject.Inspect(f, label)
	if l.failed() {
		return "", "", 0, false, false
	}
	var stream string
	switch o.Kind {
	case oleobject.Equation:
		return name, mime, 0, true, true
	case oleobject.Native:
		stream = "\x01Ole10Native"
	case oleobject.Package:
		stream = "Package"
	case oleobject.Contents:
		stream = "CONTENTS"
	case oleobject.Storage:
		return name, mime, total, false, true // a program's own storage: as it is
	default:
		return o.Name, o.MIME, total, false, true // a document at the root: the compound file
	}
	s, err := f.Open(stream)
	if err != nil {
		return "", "", 0, false, false
	}
	if s.Size() > limit(int64(len(l.buf))) {
		return name, mime, total, false, true // too large to unwrap: as it is
	}
	if o.Kind != oleobject.Native {
		return o.Name, o.MIME, s.Size(), false, true
	}
	pname, unpacked, size, ok := packaged(s)
	if !ok || l.failed() {
		return "", "", 0, false, false
	}
	if !unpacked {
		pname = o.Name
	}
	return pname, o.MIME, size, false, true
}

// prefix is how much of a "\x01Ole10Native" stream is read for the
// packager's header: its label and path, which are paths of a few
// hundred bytes.
const prefix = 64 << 10

// packaged reads the packager's header at the start of a
// "\x01Ole10Native" stream: the name of the file it wraps and the file's
// size, as oleobject's Read and Unpackage give them for the whole stream.
// Where the stream is not in the packager's form, unpacked is false and
// size is that of the native data. ok is false where the header goes past
// what was read, or the stream cannot be read.
func packaged(s *cfb.Stream) (name string, unpacked bool, size int64, ok bool) {
	total := s.Size()
	head := make([]byte, min(total, prefix))
	if n, err := s.ReadAt(head, 0); n != len(head) || err != nil && err != io.EOF {
		return "", false, 0, false
	}
	if total < 4 {
		return "", false, total, true // no length: the stream is the native data
	}
	// The native data: after its length, and no longer than it says.
	length := total - 4
	if l := int64(binary.LittleEndian.Uint32(head)); l < length {
		length = l
	}
	body := head[4:]
	if int64(len(body)) > length {
		body = body[:length]
	}
	at, declared, parsed := packagerHeader(body)
	switch {
	case !parsed && int64(len(body)) < length:
		return "", false, 0, false // the header may go on past what was read
	case !parsed, declared > length-int64(at):
		return "", false, length, true // not the packager's form: the native data
	}
	// Unpackage on the header alone, the file's size set to nothing,
	// names the file as it would on the whole stream.
	stub := append([]byte(nil), body[:at]...)
	binary.LittleEndian.PutUint32(stub[at-4:], 0)
	name, _, _, unpacked = oleobject.Unpackage(stub)
	if !unpacked {
		return "", false, length, true
	}
	return name, true, declared, true
}

// packagerHeader finds the end of the packager's header in native data:
// the offset of the file, after the 4 bytes of its size, and that size.
// It checks what Unpackage checks of the header; ok is false where one of
// those checks fails within b.
func packagerHeader(b []byte) (at int, size int64, ok bool) {
	le := binary.LittleEndian
	if len(b) < 2 || le.Uint16(b) != 2 {
		return 0, 0, false
	}
	cstring := func(from int) (int, bool) {
		if from > len(b) {
			return 0, false
		}
		i := strings.IndexByte(string(b[from:]), 0)
		if i < 0 {
			return 0, false
		}
		return from + i + 1, true
	}
	at, ok = cstring(2)
	if !ok {
		return 0, 0, false
	}
	if at, ok = cstring(at); !ok || at+8 > len(b) || le.Uint16(b[at+2:]) != 3 {
		return 0, 0, false
	}
	tmp := int64(le.Uint32(b[at+4:]))
	at += 8
	if tmp > int64(len(b)-at) || int64(at)+tmp+4 > int64(len(b)) {
		return 0, 0, false
	}
	at += int(tmp)
	size = int64(le.Uint32(b[at:]))
	return at + 4, size, true
}
