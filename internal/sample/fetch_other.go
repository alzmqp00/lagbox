//go:build !amd64

package sample

// On other processors nobody has written the few lines that empty the cache.
type path struct{}

func newPath() path { return path{} }

func (path) fetch() float64 { return 0 }
