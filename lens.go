package main

import "image"

const lensGap = 16

// Only src uses desktop coordinates. The other rectangles use renderer pixels.
type lens struct {
	box, src, dst image.Rectangle
	target        image.Rectangle
}

func (detail lens) marks() [2]image.Rectangle {
	return [2]image.Rectangle{detail.box.Inset(-1), detail.target.Inset(-1)}
}

func magnify(placement layout, remote image.Point) lens {
	if placement.dst.Empty() || !remote.In(placement.src) {
		return lens{}
	}

	pointer := placement.project(remote)

	zoom := max(4, 4*placement.output.X/placement.window.X)
	height := placement.desktopHeight()

	radius := min(18, ((placement.output.X/2-lensGap-4)/zoom-1)/2, ((height-12)/zoom-1)/2)
	if radius < 4 {
		return lens{}
	}

	side := (2*radius + 1) * zoom
	left := pointer.X + lensGap

	if left+side+4 > placement.output.X {
		left = pointer.X - lensGap - side
	}

	left = max(4, min(left, placement.output.X-side-4))
	top := max(placement.strip.Max.Y+4, min(pointer.Y-side/2, placement.output.Y-side-4))

	origin := image.Pt(left, top)
	sample := image.Rectangle{Min: remote.Sub(image.Pt(radius, radius)), Max: remote.Add(image.Pt(radius+1, radius+1))}

	src := sample.Intersect(placement.src)
	start := origin.Add(src.Min.Sub(sample.Min).Mul(zoom))
	center := origin.Add(image.Pt(radius, radius).Mul(zoom))

	return lens{
		box:    image.Rect(left, top, left+side, top+side),
		src:    src,
		dst:    image.Rectangle{Min: start, Max: start.Add(src.Size().Mul(zoom))},
		target: image.Rectangle{Min: center, Max: center.Add(image.Pt(zoom, zoom))},
	}
}
