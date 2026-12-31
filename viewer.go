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
	pendingText              keyEvent
	localCursor, fullUpdates bool
	display
	server       *client
	crop         image.Rectangle
	selecting    bool
	pick         selection
	last         image.Point
	cursorDue    time.Time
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

func (view *viewer) source() image.Rectangle {
	if view.selecting {
		return view.server.bounds
	}

	return view.crop
}

// Some servers filter cursor updates by the requested region.
func (view *viewer) requestedRegion() image.Rectangle {
	if view.fullUpdates {
		return view.server.bounds
	}

	return view.source()
}

func (view *viewer) acceptCrop(crop image.Rectangle) error {
	view.crop = crop
	if view.ui.cropChanged != nil {
		view.ui.cropChanged(describe(crop))
	}

	fmt.Printf("Selected --crop %s\n", describe(crop))

	view.fitWindow(crop, defaultSize)

	return view.selectMode(false)
}

func (view *viewer) selectMode(on bool) error {
	err := view.release()
	if err != nil {
		return err
	}

	view.selecting = on
	view.pick = selection{}

	if on {
		view.pick.move(view.layout(view.source()), view.mousePosition())
		view.title(view.pick.title())
	} else {
		err := view.resetShift()
		if err != nil {
			return err
		}

		view.title("pane   |   " + describe(view.crop))
	}

	// A pending incremental request may wait indefinitely on a quiet desktop.
	return view.server.request(view.requestedRegion(), false)
}

func (view *viewer) release() error {
	view.altGr = altGrState{}
	view.pendingText = keyEvent{}
	view.cursorDue = time.Time{}

	if view.mask != 0 {
		view.mask = 0

		err := view.server.pointer(view.last, 0)
		if err != nil {
			return err
		}
	}

	for base, keysym := range view.pressed {
		delete(view.pressed, base)

		err := view.server.key(keysym, false)
		if err != nil {
			return err
		}
	}

	return nil
}

func (view *viewer) mouse(placement layout, position image.Point, button int, down bool) error {
	if button > 3 || button < 0 {
		return nil
	}

	point, ok := placement.remote(position, view.mask != 0 && (!down || button == 0))
	if !ok {
		return nil
	}

	if button != 0 {
		bit := byte(1 << (button - 1))

		if down {
			view.mask |= bit
		} else {
			if view.mask&bit == 0 {
				return nil
			}

			view.mask &^= bit
		}
	}

	view.last = point

	// Forced refreshes only repeat a hidden cursor. The server will
	// announce the next visible shape through normal incremental updates.
	if view.server.tight && !view.server.serverCursor && !view.state.hidden && view.cursorDue.IsZero() {
		view.cursorDue = time.Now().Add(100 * time.Millisecond)
	}

	return view.server.pointer(point, view.mask)
}

func (view *viewer) wheel(placement layout, position image.Point, steps int) error {
	point, ok := placement.remote(position, false)
	if !ok {
		return nil
	}

	steps = min(32, max(-32, steps))

	if !view.invertScroll {
		steps = -steps
	}

	bit := byte(8)

	if steps < 0 {
		bit = 16
		steps = -steps
	}

	for range steps {
		err := view.server.pointer(point, view.mask|bit)
		if err != nil {
			return err
		}

		err = view.server.pointer(point, view.mask)
		if err != nil {
			return err
		}
	}

	return nil
}

// The UI owns the framebuffer from delivery until it acknowledges the frame.
func (server *client) decode(frames chan<- frame, ack, stop <-chan struct{}) {
	for {
		dirty, err := server.update()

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

func (view *viewer) run() error {
	err := view.shortcuts.initFont()
	if err != nil {
		return fmt.Errorf("load shortcut font: %w", err)
	}

	defer view.close()

	err = view.open(view.server.bounds, view.source())
	if err != nil {
		return err
	}

	err = view.upload(view.server, view.server.bounds)
	if err != nil {
		return err
	}

	view.pressed = make(map[uint32]uint32)
	defer view.release()

	err = view.selectMode(view.selecting)
	if err != nil {
		return err
	}

	if view.ui.connected != nil {
		view.ui.connected(view.server.bounds.Size())
	}

	frames := make(chan frame)
	ack := make(chan struct{})
	stop := make(chan struct{})
	defer close(stop)

	go view.server.decode(frames, ack, stop)

	var retriedLayout bool

	tick := time.NewTicker(6 * time.Millisecond)
	defer tick.Stop()

	for {
		var (
			changed bool
			shape   *cursorShape
		)

		select {
		case update := <-frames:
			if update.err != nil {
				return update.err
			}

			err := view.upload(view.server, update.dirty)
			if err != nil {
				return err
			}

			// Consume metadata before acknowledging ownership back to the decoder.
			layoutUpdate := view.server.desktop
			view.server.desktop = nil

			if layoutUpdate != nil && view.ui.layoutChanged != nil {
				view.ui.layoutChanged(layoutUpdate)
			}

			shape = view.server.cursor
			view.server.cursor = nil
			ack <- struct{}{}

			// TightVNC may reply to the first request with geometry alone.
			// Retry once without forcing a full refresh on every layout report.
			retry := layoutUpdate != nil && update.dirty.Empty() && !retriedLayout
			retriedLayout = retriedLayout || retry

			err = view.server.request(view.requestedRegion(), !retry)
			if err != nil {
				return err
			}

			changed = update.dirty.Overlaps(view.source())
		case now := <-tick.C:
			err := view.refreshCursor(now)
			if err != nil {
				return err
			}
		}

		redraw, err := view.poll()
		if err != nil {
			return err
		}

		cursorChanged, err := view.updateCursor(shape)
		if err != nil {
			return err
		}

		if changed || redraw || cursorChanged {
			placement := view.layout(view.source())
			box, zoom := view.pick.overlay(placement)

			err := view.draw(placement, box, zoom, view.shortcutMode(view.isFullscreen()))
			if err != nil {
				return err
			}
		}
	}
}

func (view *viewer) snap() {
	if !view.pick.dragging {
		view.fitWindow(view.source(), currentSize)
	}
}

func inclusive(start, end image.Point) image.Rectangle {
	rect := image.Rect(start.X, start.Y, end.X, end.Y)
	rect.Max = rect.Max.Add(image.Pt(1, 1))

	return rect
}
