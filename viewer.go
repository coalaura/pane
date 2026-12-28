package main

import (
	"errors"
	"fmt"
	"image"
	"time"
)

const (
	defaultSize sizeLimit = false
	currentSize sizeLimit = true
)

type viewer struct {
	ui                       sessionUI
	altGr                    altGrState
	localCursor, fullUpdates bool
	display
	c            *client
	crop         image.Rectangle
	selecting    bool
	pick         selection
	last         image.Point
	mask         byte
	invertScroll bool
	pressed      map[uint32]uint32
}

type frame struct {
	dirty image.Rectangle
	err   error
}

type sizeLimit bool

var errQuit = errors.New("viewer closed")

func (v *viewer) source() image.Rectangle {
	if v.selecting {
		return v.c.bounds
	}

	return v.crop
}

// Some servers filter cursor updates by the requested region.
func (v *viewer) requestedRegion() image.Rectangle {
	if v.fullUpdates {
		return v.c.bounds
	}

	return v.source()
}

func (v *viewer) acceptCrop(crop image.Rectangle) error {
	v.crop = crop
	if v.ui.cropChanged != nil {
		v.ui.cropChanged(describe(crop))
	}

	fmt.Printf("Selected --crop %s\n", describe(crop))

	v.fitWindow(crop, defaultSize)

	return v.selectMode(false)
}

func (v *viewer) selectMode(on bool) error {
	err := v.release()
	if err != nil {
		return err
	}

	v.selecting = on
	v.pick = selection{}

	if on {
		v.pick.move(v.layout(v.source()), v.mousePosition())
		v.title(v.pick.title())
	} else {
		err := v.resetShift()
		if err != nil {
			return err
		}

		v.title("pane   |   " + describe(v.crop) + "   |   F8 select   F9 fit   F11 fullscreen")
	}

	// A pending incremental request may wait indefinitely on a quiet desktop.
	return v.c.request(v.requestedRegion(), false)
}

func (v *viewer) release() error {
	v.altGr = altGrState{}
	if v.mask != 0 {
		v.mask = 0

		err := v.c.pointer(v.last, 0)
		if err != nil {
			return err
		}
	}

	for base, k := range v.pressed {
		delete(v.pressed, base)

		err := v.c.key(k, false)
		if err != nil {
			return err
		}
	}

	return nil
}

func (v *viewer) mouse(l layout, p image.Point, button int, down bool) error {
	if button > 3 || button < 0 {
		return nil
	}

	point, ok := l.remote(p, v.mask != 0 && (!down || button == 0))
	if !ok {
		return nil
	}

	if button != 0 {
		bit := byte(1 << (button - 1))

		if down {
			v.mask |= bit
		} else {
			if v.mask&bit == 0 {
				return nil
			}

			v.mask &^= bit
		}
	}

	v.last = point

	return v.c.pointer(point, v.mask)
}

func (v *viewer) wheel(l layout, p image.Point, steps int) error {
	point, ok := l.remote(p, false)
	if !ok {
		return nil
	}

	steps = min(32, max(-32, steps))

	if !v.invertScroll {
		steps = -steps
	}

	bit := byte(8)

	if steps < 0 {
		bit = 16
		steps = -steps
	}

	for range steps {
		err := v.c.pointer(point, v.mask|bit)
		if err != nil {
			return err
		}

		err = v.c.pointer(point, v.mask)
		if err != nil {
			return err
		}
	}

	return nil
}

// The UI owns the framebuffer from delivery until it acknowledges the frame.
func (c *client) decode(frames chan<- frame, ack, stop <-chan struct{}) {
	for {
		dirty, err := c.update()

		select {
		case frames <- frame{dirty, err}:
		case <-stop:
			return
		}

		select {
		case <-ack:
		case <-stop:
			return
		}
	}
}

func (v *viewer) run() error {
	defer v.close()

	err := v.open(v.c.bounds, v.source())
	if err != nil {
		return err
	}

	err = v.upload(v.c, v.c.bounds)
	if err != nil {
		return err
	}

	v.pressed = make(map[uint32]uint32)
	defer v.release()

	err = v.selectMode(v.selecting)
	if err != nil {
		return err
	}

	if v.ui.connected != nil {
		v.ui.connected()
	}

	frames := make(chan frame)
	ack := make(chan struct{})
	stop := make(chan struct{})
	defer close(stop)

	go v.c.decode(frames, ack, stop)

	tick := time.NewTicker(6 * time.Millisecond)
	defer tick.Stop()

	for {
		var (
			changed bool
			shape   *cursorShape
		)

		select {
		case f := <-frames:
			if f.err != nil {
				return f.err
			}

			err := v.upload(v.c, f.dirty)
			if err != nil {
				return err
			}

			shape = v.c.cursor
			v.c.cursor = nil
			ack <- struct{}{}

			err = v.c.request(v.requestedRegion(), true)
			if err != nil {
				return err
			}

			changed = f.dirty.Overlaps(v.source())
		case <-tick.C:
		}

		redraw, err := v.poll()
		if err != nil {
			return err
		}

		cursorChanged, err := v.updateCursor(shape)
		if err != nil {
			return err
		}

		if changed || redraw || cursorChanged {
			l := v.layout(v.source())
			box, zoom := v.pick.overlay(l)

			err := v.draw(l, box, zoom)
			if err != nil {
				return err
			}
		}
	}
}

func (v *viewer) snap() {
	if !v.pick.dragging {
		v.fitWindow(v.source(), currentSize)
	}
}

func inclusive(a, b image.Point) image.Rectangle {
	r := image.Rect(a.X, a.Y, b.X, b.Y)
	r.Max = r.Max.Add(image.Pt(1, 1))

	return r
}
