package main

/*
#cgo LDFLAGS: -lSDL2
#include <SDL2/SDL.h>
#include <stdlib.h>

enum { NOTHING, QUIT, REDRAW, FOCUS_LOST, FOCUS_GAINED, TEXT, KEY, MOVE, BUTTON, WHEEL, RESET };

typedef struct {
	int kind, x, y, code, down, repeat, mods, scan;
	char text[SDL_TEXTINPUTEVENT_TEXT_SIZE];
} input;

static input pollInput(void) {
	SDL_Event event;
	input result = {0};

	if (!SDL_PollEvent(&event)) {
		return result;
	}

	result.kind = REDRAW;

	switch (event.type) {
	case SDL_QUIT:
		result.kind = QUIT;
		break;
	case SDL_WINDOWEVENT:
		switch (event.window.event) {
		case SDL_WINDOWEVENT_FOCUS_LOST:
			result.kind = FOCUS_LOST;
			break;
		case SDL_WINDOWEVENT_FOCUS_GAINED:
			result.kind = FOCUS_GAINED;
			break;
		case SDL_WINDOWEVENT_CLOSE:
			result.kind = QUIT;
			break;
		}
		break;
	case SDL_RENDER_DEVICE_RESET:
		result.kind = RESET;
		break;
	case SDL_TEXTINPUT:
		result.kind = TEXT;
		SDL_strlcpy(result.text, event.text.text, sizeof result.text);
		break;
	case SDL_KEYDOWN:
	case SDL_KEYUP:
		result.kind = KEY;
		result.scan = event.key.keysym.scancode;
		result.code = event.key.keysym.sym;
		result.down = event.type == SDL_KEYDOWN;
		result.mods = event.key.keysym.mod;
		result.repeat = event.key.repeat;
		break;
	case SDL_MOUSEMOTION:
		result.kind = MOVE;
		result.x = event.motion.x;
		result.y = event.motion.y;
		break;
	case SDL_MOUSEBUTTONDOWN:
	case SDL_MOUSEBUTTONUP:
		result.kind = BUTTON;
		result.code = event.button.button;
		result.down = event.type == SDL_MOUSEBUTTONDOWN;
		result.x = event.button.x;
		result.y = event.button.y;
		break;
	case SDL_MOUSEWHEEL:
		result.kind = WHEEL;
		SDL_GetMouseState(&result.x, &result.y);
		result.code = event.wheel.direction == SDL_MOUSEWHEEL_FLIPPED ? -event.wheel.y : event.wheel.y;
		break;
	}

	return result;
}

static SDL_Texture *makeTexture(SDL_Renderer *renderer, int width, int height) {
	SDL_Texture *texture = SDL_CreateTexture(renderer, SDL_PIXELFORMAT_RGB888, SDL_TEXTUREACCESS_STREAMING, width, height);
	if (texture) {
		SDL_SetTextureScaleMode(texture, SDL_ScaleModeLinear);
	}

	return texture;
}
*/
import "C"

import (
	"fmt"
	"image"
	"time"
	"unsafe"
)

type display struct {
	window      *C.SDL_Window
	renderer    *C.SDL_Renderer
	texture     *C.SDL_Texture
	cursor      *C.SDL_Texture
	state       cursorState
	usingRemote bool
	focusLost   bool
	pointer     image.Point
}

var specialKeys = map[int]uint32{
	C.SDLK_BACKSPACE: 0xff08, C.SDLK_TAB: 0xff09, C.SDLK_RETURN: 0xff0d, C.SDLK_ESCAPE: 0xff1b,
	C.SDLK_INSERT: 0xff63, C.SDLK_DELETE: 0xffff, C.SDLK_HOME: 0xff50, C.SDLK_END: 0xff57,
	C.SDLK_LEFT: 0xff51, C.SDLK_UP: 0xff52, C.SDLK_RIGHT: 0xff53, C.SDLK_DOWN: 0xff54,
	C.SDLK_PAGEUP: 0xff55, C.SDLK_PAGEDOWN: 0xff56, C.SDLK_LSHIFT: 0xffe1, C.SDLK_RSHIFT: 0xffe2,
	C.SDLK_LCTRL: 0xffe3, C.SDLK_RCTRL: 0xffe4, C.SDLK_LALT: 0xffe9, C.SDLK_RALT: 0xffea,
	C.SDLK_LGUI: 0xffeb, C.SDLK_RGUI: 0xffec, C.SDLK_CAPSLOCK: 0xffe5, C.SDLK_NUMLOCKCLEAR: 0xff7f,
	C.SDLK_KP_ENTER: 0xff8d, C.SDLK_KP_0: 0xffb0, C.SDLK_KP_PLUS: 0xffab, C.SDLK_KP_MINUS: 0xffad,
	C.SDLK_KP_PERIOD: 0xffae, C.SDLK_KP_DIVIDE: 0xffaf, C.SDLK_KP_MULTIPLY: 0xffaa,
	C.SDLK_PRINTSCREEN: 0xff61, C.SDLK_PAUSE: 0xff13, C.SDLK_SCROLLLOCK: 0xff14, C.SDLK_APPLICATION: 0xff67,
}

func (d *display) open(bounds, src image.Rectangle) error {
	if C.SDL_Init(C.SDL_INIT_VIDEO) != 0 {
		return sdlError()
	}

	name := C.CString("pane")
	defer C.free(unsafe.Pointer(name))

	size := windowSize(src, image.Pt(defaultWidth, defaultHeight))

	flags := C.Uint32(C.SDL_WINDOW_RESIZABLE | C.SDL_WINDOW_ALLOW_HIGHDPI)

	d.window = C.SDL_CreateWindow(name, C.SDL_WINDOWPOS_CENTERED, C.SDL_WINDOWPOS_CENTERED, C.int(size.X), C.int(size.Y), flags)
	if d.window == nil {
		return sdlError()
	}

	C.SDL_StartTextInput()

	d.renderer = C.SDL_CreateRenderer(d.window, -1, 0)
	if d.renderer == nil {
		return sdlError()
	}

	d.texture = C.makeTexture(d.renderer, C.int(bounds.Dx()), C.int(bounds.Dy()))
	if d.texture == nil {
		C.SDL_DestroyRenderer(d.renderer)

		d.renderer = C.SDL_CreateRenderer(d.window, -1, C.SDL_RENDERER_SOFTWARE)
		if d.renderer == nil {
			return sdlError()
		}

		d.texture = C.makeTexture(d.renderer, C.int(bounds.Dx()), C.int(bounds.Dy()))
		if d.texture == nil {
			return sdlError()
		}
	}

	return nil
}

func (d *display) close() {
	if d.usingRemote {
		C.SDL_ShowCursor(C.SDL_ENABLE)
	}

	if d.cursor != nil {
		C.SDL_DestroyTexture(d.cursor)
	}

	if d.texture != nil {
		C.SDL_DestroyTexture(d.texture)
	}

	if d.renderer != nil {
		C.SDL_DestroyRenderer(d.renderer)
	}

	if d.window != nil {
		C.SDL_DestroyWindow(d.window)
	}

	C.SDL_Quit()
}

func (d *display) title(title string) {
	s := C.CString(title)
	defer C.free(unsafe.Pointer(s))

	C.SDL_SetWindowTitle(d.window, s)
}

func (d *display) layout(src image.Rectangle) layout {
	var (
		w C.int
		h C.int
		x C.int
		y C.int
	)

	C.SDL_GetWindowSize(d.window, &w, &h)
	C.SDL_GetRendererOutputSize(d.renderer, &x, &y)

	return fit(src, image.Pt(int(w), int(h)), image.Pt(int(x), int(y)))
}

func (d *display) upload(c *client, dirty image.Rectangle) error {
	if dirty.Empty() {
		return nil
	}

	r := rect(dirty)
	if C.SDL_UpdateTexture(d.texture, &r, unsafe.Pointer(&c.pixels[c.offset(dirty.Min)]), C.int(c.bounds.Dx()*4)) != 0 {
		return sdlError()
	}

	return nil
}

func (d *display) draw(l layout, selection image.Rectangle, m lens) error {
	C.SDL_SetRenderDrawColor(d.renderer, 0, 0, 0, 255)
	C.SDL_RenderClear(d.renderer)

	if !l.dst.Empty() {
		src := rect(l.src)
		dst := rect(l.dst)

		if C.SDL_RenderCopy(d.renderer, d.texture, &src, &dst) != 0 {
			return sdlError()
		}

		if d.usingRemote && d.cursor != nil {
			origin := d.pointer.Sub(d.state.shape.hot)
			dstCursor := rect(image.Rectangle{Min: origin, Max: origin.Add(d.state.shape.size)})

			if C.SDL_RenderSetClipRect(d.renderer, &dst) != 0 {
				return sdlError()
			}

			result := C.SDL_RenderCopy(d.renderer, d.cursor, nil, &dstCursor)
			C.SDL_RenderSetClipRect(d.renderer, nil)

			if result != 0 {
				return sdlError()
			}
		}

		if !selection.Empty() {
			box := rect(selection.Intersect(l.dst))

			C.SDL_SetRenderDrawColor(d.renderer, 64, 255, 190, 255)
			C.SDL_RenderDrawRect(d.renderer, &box)
		}
	}

	if !m.box.Empty() {
		bg := rect(m.box.Inset(-2))
		C.SDL_SetRenderDrawColor(d.renderer, 0, 0, 0, 255)
		C.SDL_RenderFillRect(d.renderer, &bg)

		src := rect(m.src)
		dst := rect(m.dst)

		C.SDL_SetTextureScaleMode(d.texture, C.SDL_ScaleModeNearest)

		result := C.SDL_RenderCopy(d.renderer, d.texture, &src, &dst)

		C.SDL_SetTextureScaleMode(d.texture, C.SDL_ScaleModeLinear)

		if result != 0 {
			return sdlError()
		}

		for _, mark := range m.marks() {
			outline := rect(mark.Inset(-1))
			r := rect(mark)

			C.SDL_SetRenderDrawColor(d.renderer, 0, 0, 0, 255)
			C.SDL_RenderDrawRect(d.renderer, &outline)
			C.SDL_SetRenderDrawColor(d.renderer, 255, 255, 255, 255)
			C.SDL_RenderDrawRect(d.renderer, &r)
		}
	}

	C.SDL_RenderPresent(d.renderer)

	return nil
}

func (d *display) fullscreen() error {
	var flags C.Uint32

	if C.SDL_GetWindowFlags(d.window)&C.SDL_WINDOW_FULLSCREEN == 0 {
		flags = C.SDL_WINDOW_FULLSCREEN_DESKTOP
	}

	if C.SDL_SetWindowFullscreen(d.window, flags) != 0 {
		return sdlError()
	}

	return nil
}

func (v *viewer) event(i C.input) error {
	p := image.Pt(int(i.x), int(i.y))
	down := i.down != 0

	switch i.kind {
	case C.QUIT:
		return errQuit
	case C.RESET:
		return fmt.Errorf("graphics device reset, please reconnect")
	case C.FOCUS_LOST:
		v.focusLost = true
		v.pick.dragging = false

		return v.release()
	case C.FOCUS_GAINED:
		if !v.focusLost {
			return nil
		}

		v.focusLost = false
		if !v.selecting {
			return v.resetShift()
		}

		return nil
	case C.TEXT:
		if v.selecting || !v.altGr.waiting {
			return nil
		}

		return v.committedText(C.GoString(&i.text[0]))
	case C.KEY:
		switch i.code {
		case C.SDLK_F11:
			if down && i.repeat == 0 {
				return v.fullscreen()
			}

			return nil
		case C.SDLK_F9:
			if down && i.repeat == 0 {
				v.snap()
			}

			return nil
		case C.SDLK_F8:
			if down && i.repeat == 0 {
				return v.selectMode(!v.selecting)
			}

			return nil
		case C.SDLK_ESCAPE:
			if v.selecting && down {
				return v.selectMode(false)
			}
		}

		if v.selecting {
			if down {
				return v.selectionKey(keysym(int(i.code)), i.repeat != 0)
			}

			return nil
		}

		if down && i.repeat != 0 && v.localRepeat(keysym(int(i.code))) {
			return nil
		}

		mods := modifiers{
			left:  i.mods&C.KMOD_LSHIFT != 0,
			right: i.mods&C.KMOD_RSHIFT != 0,
			caps:  i.mods&C.KMOD_CAPS != 0,
		}

		selector := i.code == C.SDLK_RALT || i.code == C.SDLK_MODE || i.scan == C.SDL_SCANCODE_RALT || i.scan == C.SDL_SCANCODE_MODE
		active := i.mods&(C.KMOD_RALT|C.KMOD_MODE) != 0
		printable := i.code >= 32 && i.code <= 0x10ffff && i.code != 127

		if i.code == C.SDLK_UNKNOWN {
			printable = i.scan >= C.SDL_SCANCODE_A && i.scan <= C.SDL_SCANCODE_SLASH || i.scan == C.SDL_SCANCODE_NONUSBACKSLASH
		}

		if down && printable && (active || v.altGr.held) {
			v.altGr.german = C.SDL_GetKeyFromScancode(C.SDL_SCANCODE_MINUS) == 'ß'
		}

		return v.handleKey(keyEvent{
			base:      keysym(int(i.code)),
			down:      down,
			selector:  selector,
			active:    active,
			printable: printable,
			mods:      mods,
		})
	case C.MOVE, C.BUTTON, C.WHEEL:
		l := v.layout(v.source())
		if l.dst.Empty() {
			return nil
		}

		if v.selecting {
			if i.kind == C.MOVE {
				v.pick.move(l, p)
			}

			if i.kind == C.BUTTON && i.code == 1 {
				if down {
					if v.pick.begin(l, p) {
						v.title(v.pick.title())
					}
				} else {
					v.finishSelection(l, p)
				}
			}

			return nil
		}

		if i.kind == C.WHEEL {
			return v.wheel(l, p, int(i.code))
		}

		button := 0

		if i.kind == C.BUTTON {
			button = int(i.code)
		}

		return v.mouse(l, p, button, down)
	}

	return nil
}

func (v *viewer) poll() (bool, error) {
	redraw := false

	for range 128 {
		i := C.pollInput()
		if i.kind == C.NOTHING {
			break
		}

		if i.kind != C.MOVE || v.selecting {
			redraw = true
		}

		err := v.event(i)
		if err != nil {
			return false, err
		}
	}

	return redraw, nil
}

func (v *viewer) updateCursor(next *cursorShape) (bool, error) {
	if v.localCursor {
		return false, nil
	}

	changed := !v.c.serverCursor && v.state.advance(next, time.Now())
	if changed {
		shape := v.state.shape

		if v.cursor != nil {
			C.SDL_DestroyTexture(v.cursor)
			v.cursor = nil
		}

		if shape != nil {
			w := C.int(shape.size.X)
			h := C.int(shape.size.Y)

			v.cursor = C.SDL_CreateTexture(v.renderer, C.SDL_PIXELFORMAT_BGRA32, C.SDL_TEXTUREACCESS_STATIC, w, h)
			if v.cursor == nil || C.SDL_SetTextureBlendMode(v.cursor, C.SDL_BLENDMODE_BLEND) != 0 ||
				C.SDL_UpdateTexture(v.cursor, nil, unsafe.Pointer(&shape.pixels[0]), 4*w) != 0 {
				return false, sdlError()
			}
		}
	}

	remote := false

	if (v.c.serverCursor || v.cursor != nil) && !v.selecting && C.SDL_GetMouseFocus() == v.window {
		var (
			x C.int
			y C.int
		)

		C.SDL_GetMouseState(&x, &y)

		l := v.layout(v.crop)
		if !l.dst.Empty() {
			p := l.pixel(image.Pt(int(x), int(y)))
			remote = p.In(l.dst)

			if remote && p != v.pointer {
				v.pointer = p
				if v.cursor != nil {
					changed = true
				}
			}
		}
	}

	if remote != v.usingRemote {
		v.usingRemote = remote
		if v.c.debugCursor {
			fmt.Printf("cursor: local pointer visible=%t\n", !remote)
		}

		if remote {
			C.SDL_ShowCursor(C.SDL_DISABLE)
		} else {
			C.SDL_ShowCursor(C.SDL_ENABLE)
		}

		changed = true
	}

	return changed, nil
}

func (d *display) fitWindow(src image.Rectangle, limit sizeLimit) {
	if C.SDL_GetWindowFlags(d.window)&(C.SDL_WINDOW_MAXIMIZED|C.SDL_WINDOW_MINIMIZED|C.SDL_WINDOW_FULLSCREEN) != 0 {
		return
	}

	bounds := image.Pt(defaultWidth, defaultHeight)

	if limit == currentSize {
		bounds = d.layout(src).window
	}

	size := windowSize(src, bounds)
	if size.X <= 0 || size.Y <= 0 {
		return
	}

	C.SDL_SetWindowSize(d.window, C.int(size.X), C.int(size.Y))
}

func (d *display) mousePosition() image.Point {
	var (
		x C.int
		y C.int
	)

	C.SDL_GetMouseState(&x, &y)

	return image.Pt(int(x), int(y))
}

func sdlError() error {
	return fmt.Errorf("SDL: %s", C.GoString(C.SDL_GetError()))
}

func rect(r image.Rectangle) C.SDL_Rect {
	return C.SDL_Rect{x: C.int(r.Min.X), y: C.int(r.Min.Y), w: C.int(r.Dx()), h: C.int(r.Dy())}
}

// Printable SDL key codes already match Latin-1 X keysyms.
func keysym(k int) uint32 {
	if (k >= 32 && k <= 126) || (k >= 160 && k <= 255) {
		return uint32(k)
	}

	if k >= C.SDLK_F1 && k <= C.SDLK_F12 {
		return uint32(0xffbe + k - C.SDLK_F1)
	}

	if k >= C.SDLK_KP_1 && k <= C.SDLK_KP_9 {
		return uint32(0xffb1 + k - C.SDLK_KP_1)
	}

	return specialKeys[k]
}
