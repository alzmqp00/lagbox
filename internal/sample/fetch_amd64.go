package sample

// flush throws n lines of memory out of every cache, so that they have to come from
// the memory itself.
//
//go:noescape
func flush(first *uint32, apart, n int)
