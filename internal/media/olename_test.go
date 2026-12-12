package media

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core/cfb"
	"github.com/go-fast-docs/go-fast-ooxml/internal/ooxmltest"
)

// sameAsUnwrap checks that nameObject, reading as little of the object as
// it needs, gives what unwrap gives for the whole object, or says it must
// read the whole.
func sameAsUnwrap(t *testing.T, label string, data []byte, limit int64) (shortcut bool) {
	t.Helper()
	const name, mime = "oleObject1.bin", "application/vnd.openxmlformats-officedocument.oleObject"
	l := &lazyAt{r: bytes.NewReader(data)}
	n, m, size, equation, ok := nameObject(l, name, mime, int64(len(data)), func(int64) int64 { return limit })
	if !ok {
		return false
	}
	wn, wm, wdata, wequation := unwrap(name, mime, data, limit)
	if equation != wequation || !equation && (n != wn || m != wm || size != int64(len(wdata))) {
		t.Errorf("%s: nameObject %q %q %d %v; unwrap %q %q %d %v", label, n, m, size, equation, wn, wm, len(wdata), wequation)
	}
	return true
}

// Every OLE object of the corpus is named, typed and measured as unwrap
// names, types and measures it, most of them from the first part of the
// object.
func TestNameObjectAsUnwrap(t *testing.T) {
	root, ok := ooxmltest.CorpusDir(t)
	if !ok {
		ooxmltest.MissingCorpus(t, root, "")
	}
	objects, short := 0, 0
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		z, err := zip.OpenReader(p)
		if err != nil {
			return nil
		}
		defer z.Close()
		for _, f := range z.File {
			if !strings.HasPrefix(strings.ToLower(path.Base(f.Name)), "oleobject") {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				continue
			}
			data, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				continue
			}
			objects++
			for _, limit := range []int64{1 << 40, int64(len(data)) / 2} {
				if sameAsUnwrap(t, p+"/"+f.Name, data, limit) && limit == 1<<40 {
					short++
				}
			}
		}
		return nil
	})
	t.Logf("%d objects, %d named from their first part", objects, short)
	if objects > 0 && short*10 < objects*9 {
		t.Errorf("only %d of %d objects named from their first part", short, objects)
	}
}

// A packaged file: named from the packager's header, whatever its size;
// a header longer than what is read first is read whole; data not in the
// packager's form is the native data.
func TestNameObjectPackaged(t *testing.T) {
	native := func(label, src string, tmp int, file []byte) []byte {
		var b bytes.Buffer
		b.Write([]byte{2, 0})
		b.WriteString(label + "\x00" + src + "\x00")
		b.Write([]byte{0, 0, 3, 0})
		binary.Write(&b, binary.LittleEndian, uint32(tmp))
		b.Write(bytes.Repeat([]byte{'t'}, tmp))
		binary.Write(&b, binary.LittleEndian, uint32(len(file)))
		b.Write(file)
		out := binary.LittleEndian.AppendUint32(nil, uint32(b.Len()))
		return append(out, b.Bytes()...)
	}
	object := func(stream []byte) []byte {
		return cfb.Write(&cfb.Node{Children: []*cfb.Node{{Name: "\x01Ole10Native", Data: stream}}})
	}
	big := bytes.Repeat([]byte("x"), 300<<10)
	for _, c := range []struct {
		name     string
		stream   []byte
		shortcut bool
	}{
		{"small", native("report.pdf", `C:\tmp\report.pdf`, 20, []byte("%PDF-1.4")), true},
		{"large file", native("setup.exe", `C:\tmp\setup.exe`, 20, big), true},
		{"no label", native("", `C:\tmp\path only.txt`, 3, []byte("text")), true},
		{"empty names", native("", "", 3, []byte("text")), true},
		{"header past the first read", native("long.txt", "a", prefix, []byte("text")), false},
		{"not packaged", append([]byte{9, 0, 0, 0}, []byte("123456789")...), true},
		{"too short", []byte{1, 2}, true},
	} {
		got := sameAsUnwrap(t, c.name, object(c.stream), 1<<40)
		if got != c.shortcut {
			t.Errorf("%s: named from its first part %v, want %v", c.name, got, c.shortcut)
		}
	}
}
