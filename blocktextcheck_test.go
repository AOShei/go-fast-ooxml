//go:build blocktextcheck

package gofastooxml_test

// blocktextCheck is set when blocktext checks the text given to
// AppendClean, which allocates.
const blocktextCheck = true
