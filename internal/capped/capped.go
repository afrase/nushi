// Package capped keeps the head of what a program prints: its first so
// many bytes, and whether more came.
package capped

// Head is an io.Writer that keeps the first Max bytes written to it and
// takes the rest without keeping it. Write always reports all of p
// written, with no error, as io.Writer's contract asks: a short count
// would end exec's copy, which closes the pipe, so the program would be
// cut off silently or die of SIGPIPE, depending on how its writes line
// up. Cut says some were dropped, for the caller to say so. One Head may
// be a command's Stdout and Stderr both: exec then writes to it from one
// goroutine at a time.
type Head struct {
	Max int
	b   []byte
	cut bool
}

// Write keeps what fits under Max of p.
func (h *Head) Write(p []byte) (int, error) {
	room := max(h.Max-len(h.b), 0)
	if len(p) > room {
		h.cut = true
	}
	h.b = append(h.b, p[:min(room, len(p))]...)
	return len(p), nil
}

// Bytes is what was kept.
func (h *Head) Bytes() []byte { return h.b }

// String is what was kept, as a string.
func (h *Head) String() string { return string(h.b) }

// Cut says more was written than was kept.
func (h *Head) Cut() bool { return h.cut }
