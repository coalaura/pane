package main

import "image"

const lensGap = 16

// Only src uses desktop coordinates. The other rectangles use renderer pixels.
type lens struct {
	box, src, dst image.Rectangle
	target        image.Rectangle
}

func (m lens) marks() [2]image.Rectangle {
	return [2]image.Rectangle{m.box.Inset(-1), m.target.Inset(-1)}
}

func magnify(l layout, remote image.Point) lens {
	if l.dst.Empty() || !remote.In(l.src) {
		return lens{}
	}

	pointer := l.project(remote)

	zoom := max(4, 4*l.output.X/l.window.X)

	radius := min(18, ((l.output.X/2-lensGap-4)/zoom-1)/2, ((l.output.Y-12)/zoom-1)/2)
	if radius < 4 {
		return lens{}
	}

	side := (2*radius + 1) * zoom
	x := pointer.X + lensGap

	if x+side+4 > l.output.X {
		x = pointer.X - lensGap - side
	}

	x = max(4, min(x, l.output.X-side-4))
	y := max(4, min(pointer.Y-side/2, l.output.Y-side-4))

	origin := image.Pt(x, y)
	sample := image.Rectangle{Min: remote.Sub(image.Pt(radius, radius)), Max: remote.Add(image.Pt(radius+1, radius+1))}

	src := sample.Intersect(l.src)
	start := origin.Add(src.Min.Sub(sample.Min).Mul(zoom))
	center := origin.Add(image.Pt(radius, radius).Mul(zoom))

	return lens{
		box:    image.Rect(x, y, x+side, y+side),
		src:    src,
		dst:    image.Rectangle{Min: start, Max: start.Add(src.Size().Mul(zoom))},
		target: image.Rectangle{Min: center, Max: center.Add(image.Pt(zoom, zoom))},
	}
}
