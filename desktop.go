package main

import (
	"fmt"
	"image"
	"time"
)

// Both extensions describe the current desktop. Pane never sends SetDesktopSize.
const (
	tightConfiguration  int32 = -222
	extendedDesktopSize int32 = -308
)

// Only geometry is persisted, never framebuffer pixels. Coordinates are relative
// to the top left of the combined desktop, just like --crop.
type desktopLayout struct {
	Width    int      `yaml:"width"`
	Height   int      `yaml:"height"`
	Monitors []string `yaml:"monitors,omitempty"`
}

func (desktop *desktopLayout) bounds() image.Rectangle {
	if desktop == nil || desktop.Width <= 0 || desktop.Height <= 0 || desktop.Width > 65535 || desktop.Height > 65535 {
		return image.Rectangle{}
	}

	return image.Rect(0, 0, desktop.Width, desktop.Height)
}

func (desktop *desktopLayout) screens() []image.Rectangle {
	if desktop.bounds().Empty() {
		return nil
	}

	var result []image.Rectangle

	for _, monitor := range desktop.Monitors {
		rect, err := parseCrop(monitor, desktop.bounds())
		if err == nil && monitor != "" {
			result = append(result, rect)
		}
	}

	return result
}

func (server *client) readLayout(enc int32, size image.Point) error {
	var buffer [16]byte

	err := server.read(buffer[:4])
	if err != nil {
		return err
	}

	count := int(buffer[0])
	desktop := desktopFor(size)

	for range count {
		// TightVNC uses four 16-bit coordinates. RFB ExtendedDesktopSize
		// adds a 32-bit screen identifier before them and flags after them.
		data := buffer[:8]

		if enc == extendedDesktopSize {
			data = buffer[:]
		}

		err = server.read(data)
		if err != nil {
			return err
		}

		if enc == extendedDesktopSize {
			data = data[4:12]
		}

		start := image.Pt(int(be.Uint16(data)), int(be.Uint16(data[2:])))
		dimensions := image.Pt(int(be.Uint16(data[4:])), int(be.Uint16(data[6:])))

		rect := image.Rectangle{Min: start, Max: start.Add(dimensions)}
		if !rect.Empty() && rect.In(desktop.bounds()) {
			desktop.Monitors = append(desktop.Monitors, describe(rect))
		}
	}

	if size != server.bounds.Size() {
		return fmt.Errorf("desktop changed to %dx%d, reconnect to refresh the display", size.X, size.Y)
	}

	server.desktop = desktop

	return nil
}

// Probe with a shared, read-only connection. A pixel update without screen
// metadata is still useful: ServerInit supplied the combined dimensions.
func (server *client) detect() (*desktopLayout, error) {
	err := server.SetReadDeadline(time.Now().Add(5 * time.Second))
	if err != nil {
		return nil, err
	}

	err = server.request(image.Rect(0, 0, 1, 1), false)
	if err != nil {
		return nil, err
	}

	for {
		dirty, err := server.update()
		if err != nil {
			return nil, err
		}

		if server.desktop != nil {
			return server.desktop, nil
		}

		if !dirty.Empty() {
			return desktopFor(server.bounds.Size()), nil
		}

		err = server.request(image.Rect(0, 0, 1, 1), false)
		if err != nil {
			return nil, err
		}
	}
}

func desktopFor(size image.Point) *desktopLayout {
	return &desktopLayout{Width: size.X, Height: size.Y}
}
