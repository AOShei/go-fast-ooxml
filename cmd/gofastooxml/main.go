// Command gofastooxml extracts Word, Excel, PowerPoint and Visio files into the
// shared document model of the go-fast libraries and prints them as JSON,
// Markdown or plain text.
//
//	gofastooxml [flags] file-or-directory...
//
// A directory stands for the Office files in it and below it: those named
// as the formats are (.docx, .xlsx, .pptx, .vsdx and their variants, .xlsb), and
// the .xml files that are Office files saved as XML (Flat OPC,
// WordprocessingML 2003, SpreadsheetML 2003), told by their root element;
// other .xml files are passed over without a word. A file named on the
// command line is read whatever its name, and one that is not an Office
// file is refused. With one
// input the JSON is indented; with several, each document is one line.
// JSON is written a part at a time, as the parts are read, so that what
// is held is about one part (a sheet, a slide, a Word document's body);
// the bytes are those of the document read whole. Should reading stop
// partway through a file (an interrupt), what was written of it is cut
// short and the command says so. Only the documents go to standard
// output: everything said about them goes to standard error, and the exit
// status is 1 if any input could not be read.
package main

import (
	"bufio"
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"

	"github.com/AOShei/go-fast-core"
	"github.com/AOShei/go-fast-ooxml"
	"github.com/AOShei/go-fast-ooxml/internal/xmlroot"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr))
}

// The extensions of the files this command picks out of a directory.
var extensions = map[string]bool{
	".docx": true, ".docm": true, ".dotx": true, ".dotm": true,
	".xlsx": true, ".xlsm": true, ".xltx": true, ".xltm": true, ".xlsb": true,
	".pptx": true, ".pptm": true, ".ppsx": true, ".ppsm": true, ".potx": true, ".potm": true,
	".vsdx": true, ".vsdm": true, ".vstx": true, ".vstm": true, ".vssx": true, ".vssm": true,
}

// officeXML reports whether the .xml file at path is an Office file saved
// as XML, by its root element. One that cannot be read is not.
func officeXML(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	switch kind, _ := xmlroot.Detect(f); kind {
	case xmlroot.FlatOPC, xmlroot.WordML, xmlroot.SpreadsheetML:
		return true
	}
	return false
}

// keysFlag is -key: each use reads the private keys in a file.
type keysFlag struct {
	keys  []crypto.Decrypter
	files []string
}

func (k *keysFlag) String() string { return strings.Join(k.files, ",") }

func (k *keysFlag) Set(path string) error {
	found, err := readKeys(path)
	if err != nil {
		return err
	}
	k.keys = append(k.keys, found...)
	k.files = append(k.files, path)
	return nil
}

// maxKeyFile bounds the size of a key file. An RSA key of 16,384 bits is
// about 12 KB in PEM.
const maxKeyFile = 1 << 20

// readKeys reads the RSA private keys in a file: PEM, with any number of
// keys and other blocks (certificates are passed over), or one key in
// DER. Keys are PKCS #1 or PKCS #8. What the file holds is never put in
// an error.
func readKeys(path string) ([]crypto.Decrypter, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxKeyFile+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxKeyFile {
		return nil, fmt.Errorf("%s: more than %d bytes, too large for a key file", path, maxKeyFile)
	}
	var keys []crypto.Decrypter
	rest, pemFile := data, false
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		pemFile = true
		var key any
		switch block.Type {
		case "RSA PRIVATE KEY":
			key, err = x509.ParsePKCS1PrivateKey(block.Bytes)
		case "PRIVATE KEY":
			key, err = x509.ParsePKCS8PrivateKey(block.Bytes)
		case "ENCRYPTED PRIVATE KEY":
			return nil, fmt.Errorf("%s: the private key is encrypted, which this command does not read", path)
		default:
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("%s: a %s block that is not a readable key", path, block.Type)
		}
		rsaKey, ok := key.(*rsa.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("%s: a %s that is not an RSA key; only RSA keys open Office files encrypted for a certificate", path, strings.ToLower(block.Type))
		}
		keys = append(keys, rsaKey)
	}
	if !pemFile {
		key, err := x509.ParsePKCS8PrivateKey(data)
		if err != nil {
			key, err = x509.ParsePKCS1PrivateKey(data)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: neither PEM nor a private key in DER (PKCS #1 or #8)", path)
		}
		rsaKey, ok := key.(*rsa.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("%s: not an RSA key; only RSA keys open Office files encrypted for a certificate", path)
		}
		keys = append(keys, rsaKey)
	}
	if len(keys) == 0 {
		return nil, fmt.Errorf("%s: no private key in it", path)
	}
	return keys, nil
}

// run is the command: it reads args and writes documents to stdout and
// messages to stderr, and returns the exit status.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("gofastooxml", flag.ContinueOnError)
	flags.SetOutput(stderr)
	var (
		format   = flags.String("format", "json", "what to print: json, markdown or text")
		output   = flags.String("o", "", "write to this file instead of standard output")
		parts    = flags.String("parts", "", "parts to read, by number: 3, or 2-5 (the body of a Word document is part 1; sheets, slides and pages count from 1)")
		images   = flags.String("images", "meta", "pictures: meta (a block for each, with its place, size and alternative text), data (their bytes too) or none")
		spans    = flags.Bool("spans", false, "report bold, italic and the like, and links, as spans")
		workers  = flags.Int("workers", 0, "sheets, slides or pages read at a time (0: one for each CPU)")
		password = flags.String("password", "", "password of an encrypted file, and of encrypted files embedded in it")
		maxSpin  = flags.Int("max-spin-count", 0, "rounds of hashing an encrypted file may ask for to try a password (0: the default, 1 million; -1: no limit)")
		maxCells = flags.Int64("max-cells", 0, "cells kept from a workbook, from the tables of a presentation, or from the shape data and data recordsets of a drawing (0: the default, 20 million; -1: no limit)")
		maxBytes = flags.Int64("max-decoded-bytes", 0, "decompressed bytes read from a file (0: the default, 2 GiB; -1: no limit)")
		maxText  = flags.Int64("max-text-bytes", 0, "bytes of text a document and the files embedded in it may hold (0: the default, 256 MiB; -1: no limit)")
		quiet    = flags.Bool("quiet", false, "say nothing about files that were read; failures are still reported")
		version  = flags.Bool("version", false, "print the version and exit")
	)
	// The render flags shared by every go-fast command, defined by core.
	renderFlags := gofastcore.AddRenderFlags(flags)
	var keys keysFlag
	flags.Var(&keys, "key", "file of a private key (RSA; PEM or DER, PKCS #1 or #8) for a file encrypted for its certificate, and for encrypted files embedded in it; may be given more than once")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "usage: gofastooxml [flags] file-or-directory...")
		fmt.Fprintln(stderr, "Extracts Word, Excel, PowerPoint and Visio files. A directory stands for the Office files in it and below it.")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *version {
		fmt.Fprintln(stdout, "gofastooxml", moduleVersion())
		return 0
	}
	fail := func(format string, args ...any) int {
		fmt.Fprintf(stderr, "gofastooxml: "+format+"\n", args...)
		return 2
	}
	if flags.NArg() == 0 {
		flags.Usage()
		return 2
	}
	if *format != "json" && *format != "markdown" && *format != "text" {
		return fail("unknown format %q: json, markdown or text", *format)
	}
	opts := gofastcore.Options{Workers: *workers, Spans: *spans, Password: *password, Keys: keys.keys}
	opts.Limits.MaxDecodedBytes, opts.Limits.MaxTextBytes = *maxBytes, *maxText
	switch *images {
	case "none":
		opts.Images = gofastcore.ImagesNone
	case "meta":
		opts.Images = gofastcore.ImagesMeta
	case "data":
		opts.Images = gofastcore.ImagesData
	default:
		return fail("unknown value %q for -images: none, meta or data", *images)
	}
	if *parts != "" {
		first, last, ok := strings.Cut(*parts, "-")
		if !ok {
			last = first
		}
		a, err1 := strconv.Atoi(strings.TrimSpace(first))
		b, err2 := strconv.Atoi(strings.TrimSpace(last))
		if err1 != nil || err2 != nil || a < 1 || b < a {
			return fail("-parts wants a number or a range such as 2-5, not %q", *parts)
		}
		opts.Parts = gofastcore.PartRange{First: a, Last: b}
	}
	extractor := &gofastooxml.Extractor{MaxCells: *maxCells, MaxSpinCount: *maxSpin}
	opts.Child = children(extractor)

	// The inputs: the files named, and the Office files in the
	// directories named.
	var inputs []string
	status := 0
	for _, arg := range flags.Args() {
		info, err := os.Stat(arg)
		if err != nil {
			fmt.Fprintf(stderr, "gofastooxml: %v\n", err)
			status = 1
			continue
		}
		if !info.IsDir() {
			inputs = append(inputs, arg)
			continue
		}
		var found []string
		err = filepath.WalkDir(arg, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				fmt.Fprintf(stderr, "gofastooxml: %v\n", err)
				status = 1
				return nil
			}
			// Office keeps a lock file named "~$..." beside an open file.
			if d.IsDir() || strings.HasPrefix(d.Name(), "~$") {
				return nil
			}
			switch ext := strings.ToLower(filepath.Ext(path)); {
			case extensions[ext]:
				found = append(found, path)
			case ext == ".xml" && officeXML(path):
				found = append(found, path)
			}
			return nil
		})
		if err != nil {
			fmt.Fprintf(stderr, "gofastooxml: %v\n", err)
			status = 1
		}
		sort.Strings(found)
		inputs = append(inputs, found...)
	}

	out := stdout
	if *output != "" {
		file, err := os.Create(*output)
		if err != nil {
			fmt.Fprintf(stderr, "gofastooxml: %v\n", err)
			return 1
		}
		defer file.Close()
		out = file
	}
	w := bufio.NewWriter(out)
	defer w.Flush()
	render := &gofastcore.RenderOptions{}
	renderFlags.Apply(render)

	written := 0
	for _, path := range inputs {
		if ctx.Err() != nil {
			fmt.Fprintln(stderr, "gofastooxml: interrupted")
			return 1
		}
		o := opts
		o.Name = filepath.Base(path)
		if *format == "json" {
			// JSON is written a part at a time, as the parts are read.
			warnings, started, err := streamFile(ctx, extractor, path, &o, w, len(inputs) == 1)
			if err != nil {
				if started {
					// What was written of the document is cut short.
					w.Flush()
					fmt.Fprintf(stderr, "%s: %v; the output for it is cut short\n", path, err)
					return 1
				}
				fmt.Fprintf(stderr, "%s: %v\n", path, err)
				status = 1
				continue
			}
			if !*quiet {
				if note := remarks(warnings); note != "" {
					fmt.Fprintf(stderr, "%s: %s\n", path, note)
				}
			}
			if err := w.Flush(); err != nil {
				fmt.Fprintf(stderr, "gofastooxml: writing %s: %v\n", path, err)
				return 1
			}
			written++
			continue
		}
		doc, err := extractor.ExtractFile(ctx, path, &o)
		if err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", path, err)
			status = 1
			continue
		}
		if !*quiet {
			var all []gofastcore.Warning
			for _, w := range doc.AllWarnings() {
				all = append(all, w)
			}
			if note := remarks(all); note != "" {
				fmt.Fprintf(stderr, "%s: %s\n", path, note)
			}
		}
		switch *format {
		case "markdown":
			if len(inputs) > 1 {
				if written > 0 {
					fmt.Fprintln(w)
				}
				fmt.Fprintf(w, "<!-- %s -->\n\n", strings.ReplaceAll(path, "--", "- -"))
			}
			if err = doc.WriteMarkdown(w, render); err == nil {
				_, err = fmt.Fprintln(w)
			}
		default:
			if len(inputs) > 1 {
				if written > 0 {
					fmt.Fprintln(w)
				}
				fmt.Fprintf(w, "==> %s <==\n", path)
			}
			if err = doc.WriteText(w, render); err == nil {
				_, err = fmt.Fprintln(w)
			}
		}
		if err == nil {
			err = w.Flush()
		}
		if err != nil {
			fmt.Fprintf(stderr, "gofastooxml: writing %s: %v\n", path, err)
			return 1
		}
		written++
	}
	return status
}

// streamFile opens the file at path and writes it as JSON a part at a
// time (streamJSON).
func streamFile(ctx context.Context, e *gofastooxml.Extractor, path string, o *gofastcore.Options, w *bufio.Writer, indent bool) ([]gofastcore.Warning, bool, error) {
	f, err := e.Open(path, o)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	return streamJSON(ctx, f, w, indent)
}

// remarks sums up what a document's warnings, its own and its parts',
// say that a person running the command would want to know without
// reading the JSON: anything of severity error.
func remarks(warnings []gofastcore.Warning) string {
	counts := map[string]int{}
	for _, w := range warnings {
		if w.Severity == gofastcore.SeverityError {
			counts[w.Code]++
		}
	}
	if len(counts) == 0 {
		return ""
	}
	codes := make([]string, 0, len(counts))
	for code := range counts {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	for i, code := range codes {
		if n := counts[code]; n > 1 {
			codes[i] = fmt.Sprintf("%s (%d)", code, n)
		}
	}
	return "warnings: " + strings.Join(codes, ", ")
}

// moduleVersion is the version this command was built from.
func moduleVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}

// children reads the files embedded in a document that are Office files,
// with this library. Anything else (a PDF, an image, an RTF file) is
// refused with ErrUnsupported, so it is listed with child.unsupported,
// whose message says that this command reads Office files only and that
// the command gofast of github.com/AOShei/go-fast reads the others, as
// does the message of a zip or a 97-2003 file the library refuses; an
// Office file this library cannot read stays child.failed. An Office file
// here is what its first bytes say may be one: a zip archive, a compound
// file (an encrypted file, or one of the 97-2003 formats, which the
// library refuses itself) or XML (an Office document saved as XML).
func children(extractor *gofastooxml.Extractor) gofastcore.ChildFunc {
	return func(ctx context.Context, name, mime string, r io.ReaderAt, size int64, o *gofastcore.Options) (*gofastcore.Document, error) {
		head := make([]byte, min(size, 512))
		n, _ := r.ReadAt(head, 0)
		if !officeBytes(head[:n]) {
			return nil, fmt.Errorf("%w: not an Office file, which is all gofastooxml reads; %s", gofastcore.ErrUnsupported, readByGofast)
		}
		doc, err := extractor.Extract(ctx, r, size, o)
		if errors.Is(err, gofastcore.ErrUnsupported) {
			// A zip that is not an Office file, a 97-2003 file.
			err = fmt.Errorf("%w; %s", err, readByGofast)
		}
		return doc, err
	}
}

// readByGofast ends the message of an embedded file this command does
// not read.
const readByGofast = "the command gofast of github.com/AOShei/go-fast reads embedded files of every go-fast format"

// officeBytes reports whether the start of a file may be an Office file:
// a zip archive, a compound file, or XML (after a byte order mark and
// white space).
func officeBytes(head []byte) bool {
	switch {
	case strings.HasPrefix(string(head), "PK\x03\x04"), strings.HasPrefix(string(head), "PK\x05\x06"):
		return true
	case strings.HasPrefix(string(head), "\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1"):
		return true
	}
	t := string(head)
	if strings.HasPrefix(t, "\xFF\xFE") || strings.HasPrefix(t, "\xFE\xFF") {
		t = strings.ReplaceAll(t[2:], "\x00", "") // UTF-16: its ASCII is enough here
	}
	t = strings.TrimLeft(strings.TrimPrefix(t, "\xEF\xBB\xBF"), " \t\r\n")
	return strings.HasPrefix(t, "<")
}
