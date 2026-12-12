package types

// DiskWrite is one store snapshot to persist. Done receives the write error
// (or nil). Buffer Done so the writer never blocks on a caller that already left.
type DiskWrite struct {
	Path string
	Data []byte
	Done chan error
}
