package main

import "image"

// The first BGRX pixel corresponds to source.Min in desktop coordinates.
type packedFrame struct {
	source image.Rectangle
	pixels []byte
}

func (frame *packedFrame) update(server *client, source, dirty image.Rectangle) {
	if source != frame.source {
		bytes := source.Dx() * source.Dy() * 4
		if cap(frame.pixels) < bytes {
			frame.pixels = make([]byte, bytes)
		} else {
			frame.pixels = frame.pixels[:bytes]
		}

		frame.source = source
		dirty = source
	}

	region := source.Intersect(dirty)
	if region.Empty() {
		return
	}

	inStride := 4 * server.bounds.Dx()
	outStride := 4 * source.Dx()
	start := region.Min.Sub(source.Min)
	src := server.offset(region.Min)
	dst := start.Y*outStride + 4*start.X
	rowBytes := 4 * region.Dx()

	for range region.Dy() {
		copy(frame.pixels[dst:dst+rowBytes], server.pixels[src:src+rowBytes])

		src += inStride
		dst += outStride
	}
}
