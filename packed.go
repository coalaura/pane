package main

import "image"

// The first BGRX pixel corresponds to source.Min in desktop coordinates.
type packedFrame struct {
	source image.Rectangle
	pixels []byte
}

func (f *packedFrame) update(c *client, source, dirty image.Rectangle) {
	if source != f.source {
		n := source.Dx() * source.Dy() * 4
		if cap(f.pixels) < n {
			f.pixels = make([]byte, n)
		} else {
			f.pixels = f.pixels[:n]
		}

		f.source = source
		dirty = source
	}

	r := source.Intersect(dirty)
	if r.Empty() {
		return
	}

	inStride := 4 * c.bounds.Dx()
	outStride := 4 * source.Dx()
	start := r.Min.Sub(source.Min)
	src := c.offset(r.Min)
	dst := start.Y*outStride + 4*start.X
	n := 4 * r.Dx()

	for range r.Dy() {
		copy(f.pixels[dst:dst+n], c.pixels[src:src+n])

		src += inStride
		dst += outStride
	}
}
