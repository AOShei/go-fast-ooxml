//go:build blocktextcheck

package dml

// blocktextCheck is set when blocktext checks the text given to
// AppendClean, which allocates.
const blocktextCheck = true
