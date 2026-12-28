package main

import (
	"image"
	"image/color"
	"image/draw"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	fixedpoint "golang.org/x/image/math/fixed"
)

const shortcutTextSize = 13

const (
	selectRegion shortcut = iota
	fitWindow
	enterFullscreen
	exitFullscreen
	dragToSelect
	adjustPixel
	switchCorner
	applyCrop
	minimumCrop
	cancelCrop
	shortcutCount
)

const (
	viewHints shortcutMode = iota
	fullscreenHints
	selectHints
	selectFullscreenHints
	reviewHints
	reviewFullscreenHints
	smallCropHints
	smallCropFullscreenHints
)

type shortcut uint8
type shortcutMode uint8

type shortcutLabel struct {
	key, action string
}

type shortcutStrip struct {
	regular      *opentype.Font
	face         font.Face
	textSize     int
	keyWidths    [shortcutCount]int
	widths       [shortcutCount]int
	minWidth     int
	layoutWidth  int
	layoutHeight int
	pixels       *image.RGBA
	paintedMode  shortcutMode
}

var shortcutLabels = [shortcutCount]shortcutLabel{
	selectRegion:    {"F8", "Select region"},
	fitWindow:       {"F9", "Fit window"},
	enterFullscreen: {"F11", "Fullscreen"},
	exitFullscreen:  {"F11", "Exit fullscreen"},
	dragToSelect:    {"", "Drag to select"},
	adjustPixel:     {"Arrows", "Adjust 1px"},
	switchCorner:    {"Tab", "Switch corner"},
	applyCrop:       {"Enter", "Apply"},
	minimumCrop:     {"", "Minimum 5x5"},
	cancelCrop:      {"Esc", "Cancel"},
}

var shortcutModes = [...][]shortcut{
	viewHints:                {selectRegion, fitWindow, enterFullscreen},
	fullscreenHints:          {selectRegion, exitFullscreen},
	selectHints:              {dragToSelect, adjustPixel, cancelCrop},
	selectFullscreenHints:    {dragToSelect, adjustPixel, cancelCrop, exitFullscreen},
	reviewHints:              {adjustPixel, switchCorner, applyCrop, cancelCrop},
	reviewFullscreenHints:    {adjustPixel, switchCorner, applyCrop, cancelCrop, exitFullscreen},
	smallCropHints:           {adjustPixel, switchCorner, minimumCrop, cancelCrop},
	smallCropFullscreenHints: {adjustPixel, switchCorner, minimumCrop, cancelCrop, exitFullscreen},
}

// Neutral colors let the same pixels be drawn by SDL (RGBA) and Win32 (BGRA).
var (
	stripBackground = image.NewUniform(color.Gray{Y: 28})
	stripBorder     = image.NewUniform(color.Gray{Y: 62})
	stripKeycap     = image.NewUniform(color.Gray{Y: 57})
	stripKeyText    = image.NewUniform(color.Gray{Y: 247})
	stripActionText = image.NewUniform(color.Gray{Y: 220})
)

func (view *viewer) shortcutMode(fullscreen bool) shortcutMode {
	mode := viewHints

	if view.selecting {
		mode = selectHints

		if view.pick.reviewing {
			mode = reviewHints

			if !view.pick.valid() {
				mode = smallCropHints
			}
		}
	}

	if fullscreen {
		// Each fullscreen variant follows its windowed mode.
		mode++
	}

	return mode
}

func (screen *display) layout(src image.Rectangle) layout {
	window, output, textSize := screen.dimensions()
	height := screen.shortcuts.height(output.X, textSize)
	height = min(height, max(0, output.Y-2*textSize))

	return fitDesktop(src, window, output, height)
}

func (strip *shortcutStrip) windowSize(src image.Rectangle, bounds image.Point, textSize int) image.Point {
	strip.setTextSize(textSize)

	width := bounds.X
	minWidth := min(bounds.X, strip.minWidth)

	for {
		height := strip.height(width, textSize)

		size := windowSize(src, image.Pt(bounds.X, bounds.Y-height))
		if size.X <= 0 || size.Y <= 0 {
			return bounds
		}

		size.X = max(size.X, minWidth)

		if strip.height(size.X, textSize) == height {
			size.Y = min(bounds.Y, max(size.Y, 2*textSize)+height)

			return size
		}

		width = size.X
	}
}

func (strip *shortcutStrip) setTextSize(size int) {
	if size == strip.textSize {
		return
	}

	strip.face, _ = opentype.NewFace(strip.regular, &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: font.HintingFull})
	strip.textSize = size
	strip.layoutWidth = 0
	strip.pixels = nil
	strip.minWidth = 0

	for index, label := range shortcutLabels {
		width := font.MeasureString(strip.face, label.action).Ceil()

		if label.key != "" {
			strip.keyWidths[index] = font.MeasureString(strip.face, label.key).Ceil() + 2*(size/3)
			width += strip.keyWidths[index] + size/2
		}

		strip.widths[index] = width
		strip.minWidth = max(strip.minWidth, width+2*(size*3/4))
	}
}

func (strip *shortcutStrip) height(width, textSize int) int {
	if width <= 0 {
		return 0
	}

	strip.setTextSize(textSize)

	if width != strip.layoutWidth {
		// Reserve the same space through mode changes so the desktop doesn't jump.
		strip.layoutWidth = width
		strip.layoutHeight = strip.rows(width) * 2 * textSize
	}

	return strip.layoutHeight
}

func (strip *shortcutStrip) rows(width int) int {
	rows := 1

	for _, hints := range shortcutModes {
		rows = max(rows, strip.flow(hints, width, 0, nil))
	}

	return rows
}

func (strip *shortcutStrip) paint(mode shortcutMode, size image.Point) (*image.RGBA, bool) {
	if strip.pixels != nil && strip.pixels.Bounds().Size() == size && strip.paintedMode == mode {
		return strip.pixels, false
	}

	if strip.pixels == nil || strip.pixels.Bounds().Size() != size {
		strip.pixels = image.NewRGBA(image.Rectangle{Max: size})
	}

	bounds := strip.pixels.Bounds()
	draw.Draw(strip.pixels, bounds, stripBackground, image.Point{}, draw.Src)
	draw.Draw(strip.pixels, image.Rect(0, 0, size.X, 1), stripBorder, image.Point{}, draw.Src)

	hints := shortcutModes[mode]
	rows := strip.flow(hints, size.X, 0, nil)
	top := max(0, (size.Y-rows*2*strip.textSize)/2)
	drawer := font.Drawer{Dst: strip.pixels, Face: strip.face}

	strip.flow(hints, size.X, top, &drawer)
	strip.paintedMode = mode

	return strip.pixels, true
}

func (strip *shortcutStrip) flow(hints []shortcut, width, top int, drawer *font.Drawer) int {
	size := strip.textSize
	padding := size * 3 / 4
	left := padding
	row := 0

	for _, hint := range hints {
		if left > padding && left+strip.widths[hint]+padding > width {
			row++
			left = padding
		}

		if drawer != nil {
			strip.drawHint(drawer, hint, left, top+(2*row+1)*size)
		}

		left += strip.widths[hint] + size
	}

	return row + 1
}

func (strip *shortcutStrip) drawHint(drawer *font.Drawer, hint shortcut, left, center int) {
	size := strip.textSize
	metrics := strip.face.Metrics()
	baseline := center + ((metrics.Ascent - metrics.Descent) / 2).Round()
	label := shortcutLabels[hint]

	keyWidth := strip.keyWidths[hint]
	if keyWidth != 0 {
		keycap := image.Rect(left, center-size*3/4, left+keyWidth, center+size*3/4)
		draw.Draw(drawer.Dst, keycap, stripKeycap, image.Point{}, draw.Src)

		drawer.Src = stripKeyText
		drawer.Dot = fixedpoint.P(left+size/3, baseline)
		drawer.DrawString(label.key)

		left += keyWidth + size/2
	}

	drawer.Src = stripActionText
	drawer.Dot = fixedpoint.P(left, baseline)
	drawer.DrawString(label.action)
}

func (strip *shortcutStrip) initFont() error {
	regular, err := opentype.Parse(goregular.TTF)
	if err != nil {
		return err
	}

	strip.regular = regular

	return nil
}
