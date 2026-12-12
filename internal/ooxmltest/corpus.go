package ooxmltest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// File is one entry of a manifest: a generated fixture (testdata/fixtures.json,
// file committed) or a corpus file (testdata/corpus.json, file downloaded by
// testdata/fetch.py and not committed).
type File struct {
	// Name identifies the file in test output and is unique in its manifest.
	Name string `json:"name"`
	// Format is docx, xlsx or pptx.
	Format string `json:"format"`
	// Path is relative to testdata/.
	Path string `json:"path"`
	// URL is where a corpus file is downloaded from; empty for fixtures.
	URL    string `json:"url,omitempty"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
	// Producer is the application that wrote the file, from the file's own
	// properties: "Microsoft Office Word", "LibreOffice", "python-docx", ...
	Producer string `json:"producer,omitempty"`
	Licence  string `json:"licence"`
	// Expect is the path, relative to testdata/, of the expected content
	// of a generated fixture, in the JSON form of gofastcore.Document.
	Expect string `json:"expect,omitempty"`
	// Variant names the fixture this file is another producer's version
	// of; it then shares that fixture's expected content.
	Variant string `json:"variant,omitempty"`
	// Note says what the file is for, or what is unusual about it.
	Note string `json:"note,omitempty"`
	// Password opens the file, if it is encrypted
	// (testdata/encrypted.json).
	Password string `json:"password,omitempty"`
}

// LoadManifest reads testdata/<name> under the repository root.
func LoadManifest(t testing.TB, name string) []File {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(Root(t), "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var files []File
	if err := json.Unmarshal(data, &files); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	seen := map[string]bool{}
	for _, f := range files {
		if f.Name == "" || f.Path == "" || f.SHA256 == "" || f.Licence == "" {
			t.Fatalf("%s: entry %+v lacks a name, path, hash or licence", name, f)
		}
		if seen[f.Name] {
			t.Fatalf("%s: duplicate name %q", name, f.Name)
		}
		seen[f.Name] = true
	}
	return files
}

// Read returns the file's bytes after checking them against the manifest
// hash. A file that is not present is skipped when optional is true (corpus
// files, which each developer downloads) and fails the test otherwise
// (fixtures, which are committed).
func (f File) Read(t testing.TB, optional bool) []byte {
	t.Helper()
	path := filepath.Join(Root(t), "testdata", filepath.FromSlash(f.Path))
	data, err := os.ReadFile(path)
	if err != nil {
		if optional && os.IsNotExist(err) {
			t.Skipf("%s is not downloaded; run testdata/fetch.py", f.Path)
		}
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	if got := hex.EncodeToString(sum[:]); got != f.SHA256 {
		t.Fatalf("%s: sha256 is %s, manifest says %s", f.Path, got, f.SHA256)
	}
	return data
}

// AbsPath returns the file's location on disk.
func (f File) AbsPath(t testing.TB) string {
	return filepath.Join(Root(t), "testdata", filepath.FromSlash(f.Path))
}

// CorpusRequired names the environment variable that, set to any value,
// makes a test whose corpus is missing fail rather than be skipped: for a
// run that is to cover the corpus, such as the one before a push.
const CorpusRequired = "GOFASTOOXML_CORPUS_REQUIRED"

// CorpusDir returns testdata/corpus under the repository root, or the
// directory elem names below it, and whether it is there. A symbolic link
// is resolved: a walk does not go into a root that is one.
func CorpusDir(t testing.TB, elem ...string) (string, bool) {
	t.Helper()
	dir := filepath.Join(append([]string{Root(t), "testdata", "corpus"}, elem...)...)
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return dir, false
	}
	info, err := os.Stat(resolved)
	return resolved, err == nil && info.IsDir()
}

// MissingCorpus ends a test whose corpus, dir, is missing or holds too few
// files: the test is skipped, saying so and what it checked without it
// (checked, if not empty), or fails where CorpusRequired is set. A test
// that reads the corpus does not pass on its fixtures alone.
func MissingCorpus(t testing.TB, dir, checked string) {
	t.Helper()
	if rel, err := filepath.Rel(Root(t), dir); err == nil {
		dir = rel
	}
	msg := fmt.Sprintf("%s is missing or not fetched (testdata/fetch.py, testdata/soak.py; in a worktree, link it in: ln -s or cp -al)", dir)
	if checked != "" {
		msg += "; checked without it: " + checked
	}
	if os.Getenv(CorpusRequired) != "" {
		t.Fatalf("%s, and %s is set", msg, CorpusRequired)
	}
	t.Skip(msg)
}
