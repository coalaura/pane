package main

/*
#cgo LDFLAGS: -lSDL2
#include <SDL2/SDL.h>
#include <stdlib.h>

enum { NOTHING, QUIT, REDRAW, FOCUS_LOST, FOCUS_GAINED, TEXT, KEY, MOVE, BUTTON, WHEEL, RESET };

typedef struct {
	int kind, mouseX, mouseY, code, down, repeat, mods, scan;
	char text[SDL_TEXTINPUTEVENT_TEXT_SIZE];
} input;

static int initVideo(void) {
	// SDL2 tries X11 first, where XWayland can hide the compositor's scale.
	if (SDL_getenv("WAYLAND_DISPLAY") || SDL_getenv("WAYLAND_SOCKET")) {
		SDL_SetHint("SDL_VIDEODRIVER", "wayland,x11");
	}

	// Keep window coordinates logical and renderer output in pixels on sdl2-compat.
	SDL_SetHint("SDL_VIDEO_WAYLAND_SCALE_TO_DISPLAY", "0");

	return SDL_Init(SDL_INIT_VIDEO);
}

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
		result.mouseX = event.motion.x;
		result.mouseY = event.motion.y;
		break;
	case SDL_MOUSEBUTTONDOWN:
	case SDL_MOUSEBUTTONUP:
		result.kind = BUTTON;
		result.code = event.button.button;
		result.down = event.type == SDL_MOUSEBUTTONDOWN;
		result.mouseX = event.button.x;
		result.mouseY = event.button.y;
		break;
	case SDL_MOUSEWHEEL:
		result.kind = WHEEL;
		SDL_GetMouseState(&result.mouseX, &result.mouseY);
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

static SDL_Cursor *makeCursor(void *pixels, int width, int height, int left, int top) {
	SDL_Surface *surface = SDL_CreateRGBSurfaceWithFormatFrom(pixels, width, height, 32, 4 * width, SDL_PIXELFORMAT_BGRA32);
	if (!surface) {
		return NULL;
	}

	SDL_Cursor *cursor = SDL_CreateColorCursor(surface, left, top);
	SDL_FreeSurface(surface);
	return cursor;
}
*/
import "C"

import (
	"fmt"
	"image"
	"unsafe"
)

type display struct {
	window       *C.SDL_Window
	renderer     *C.SDL_Renderer
	texture      *C.SDL_Texture
	cursor       *C.SDL_Texture
	nativeCursor *C.SDL_Cursor
	stripTexture *C.SDL_Texture
	stripSize    image.Point
	shortcuts    shortcutStrip
	state        cursorState
	usingRemote  bool
	focusLost    bool
	pointer      image.Point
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

func (screen *display) open(bounds, src image.Rectangle) error {
	if C.initVideo() != 0 {
		return sdlError()
	}

	name := C.CString("pane")
	defer C.free(unsafe.Pointer(name))

	size := screen.shortcuts.windowSize(src, image.Pt(defaultWidth, defaultHeight), shortcutTextSize)

	flags := C.Uint32(C.SDL_WINDOW_RESIZABLE | C.SDL_WINDOW_ALLOW_HIGHDPI)

	screen.window = C.SDL_CreateWindow(name, C.SDL_WINDOWPOS_CENTERED, C.SDL_WINDOWPOS_CENTERED, C.int(size.X), C.int(size.Y), flags)
	if screen.window == nil {
		return sdlError()
	}

	C.SDL_SetWindowMinimumSize(screen.window, C.int(screen.shortcuts.minWidth), 4*shortcutTextSize)
	C.SDL_StartTextInput()

	screen.renderer = C.SDL_CreateRenderer(screen.window, -1, 0)
	if screen.renderer == nil {
		return sdlError()
	}

	screen.texture = C.makeTexture(screen.renderer, C.int(bounds.Dx()), C.int(bounds.Dy()))
	if screen.texture == nil {
		C.SDL_DestroyRenderer(screen.renderer)

		screen.renderer = C.SDL_CreateRenderer(screen.window, -1, C.SDL_RENDERER_SOFTWARE)
		if screen.renderer == nil {
			return sdlError()
		}

		screen.texture = C.makeTexture(screen.renderer, C.int(bounds.Dx()), C.int(bounds.Dy()))
		if screen.texture == nil {
			return sdlError()
		}
	}

	return nil
}

func (screen *display) close() {
	if screen.usingRemote {
		C.SDL_ShowCursor(C.SDL_ENABLE)
	}

	screen.freeCursor()

	if screen.texture != nil {
		C.SDL_DestroyTexture(screen.texture)
	}

	if screen.stripTexture != nil {
		C.SDL_DestroyTexture(screen.stripTexture)
	}

	if screen.renderer != nil {
		C.SDL_DestroyRenderer(screen.renderer)
	}

	if screen.window != nil {
		C.SDL_DestroyWindow(screen.window)
	}

	C.SDL_Quit()
}

func (screen *display) title(title string) {
	caption := C.CString(title)
	defer C.free(unsafe.Pointer(caption))

	C.SDL_SetWindowTitle(screen.window, caption)
}

func (screen *display) dimensions() (image.Point, image.Point, int) {
	var (
		width        C.int
		height       C.int
		outputWidth  C.int
		outputHeight C.int
	)

	C.SDL_GetWindowSize(screen.window, &width, &height)
	C.SDL_GetRendererOutputSize(screen.renderer, &outputWidth, &outputHeight)

	textSize := shortcutTextSize

	if height > 0 && outputHeight > 0 {
		textSize = max(1, scaleEdge(shortcutTextSize, int(height), int(outputHeight)))
	}

	return image.Pt(int(width), int(height)), image.Pt(int(outputWidth), int(outputHeight)), textSize
}

func (screen *display) upload(server *client, dirty image.Rectangle) error {
	if dirty.Empty() {
		return nil
	}

	region := rect(dirty)
	if C.SDL_UpdateTexture(screen.texture, &region, unsafe.Pointer(&server.pixels[server.offset(dirty.Min)]), C.int(server.bounds.Dx()*4)) != 0 {
		return sdlError()
	}

	return nil
}

func (screen *display) draw(placement layout, selection image.Rectangle, detail lens, mode shortcutMode) error {
	C.SDL_SetRenderDrawColor(screen.renderer, 0, 0, 0, 255)
	C.SDL_RenderClear(screen.renderer)

	if !placement.dst.Empty() {
		src := rect(placement.src)
		dst := rect(placement.dst)

		if C.SDL_RenderCopy(screen.renderer, screen.texture, &src, &dst) != 0 {
			return sdlError()
		}

		if screen.usingRemote && screen.cursor != nil {
			origin := screen.pointer.Sub(screen.state.shape.hot)
			dstCursor := rect(image.Rectangle{Min: origin, Max: origin.Add(screen.state.shape.size)})

			if C.SDL_RenderSetClipRect(screen.renderer, &dst) != 0 {
				return sdlError()
			}

			result := C.SDL_RenderCopy(screen.renderer, screen.cursor, nil, &dstCursor)
			C.SDL_RenderSetClipRect(screen.renderer, nil)

			if result != 0 {
				return sdlError()
			}
		}

		if !selection.Empty() {
			box := rect(selection.Intersect(placement.dst))

			C.SDL_SetRenderDrawColor(screen.renderer, C.Uint8(accent.R), C.Uint8(accent.G), C.Uint8(accent.B), C.Uint8(accent.A))
			C.SDL_RenderDrawRect(screen.renderer, &box)
		}
	}

	if !detail.box.Empty() {
		bg := rect(detail.box.Inset(-2))
		C.SDL_SetRenderDrawColor(screen.renderer, 0, 0, 0, 255)
		C.SDL_RenderFillRect(screen.renderer, &bg)

		src := rect(detail.src)
		dst := rect(detail.dst)

		C.SDL_SetTextureScaleMode(screen.texture, C.SDL_ScaleModeNearest)

		result := C.SDL_RenderCopy(screen.renderer, screen.texture, &src, &dst)

		C.SDL_SetTextureScaleMode(screen.texture, C.SDL_ScaleModeLinear)

		if result != 0 {
			return sdlError()
		}

		for _, mark := range detail.marks() {
			outline := rect(mark.Inset(-1))
			region := rect(mark)

			C.SDL_SetRenderDrawColor(screen.renderer, 0, 0, 0, 255)
			C.SDL_RenderDrawRect(screen.renderer, &outline)
			C.SDL_SetRenderDrawColor(screen.renderer, 255, 255, 255, 255)
			C.SDL_RenderDrawRect(screen.renderer, &region)
		}
	}

	if !placement.strip.Empty() {
		err := screen.drawShortcuts(placement.strip, mode)
		if err != nil {
			return err
		}
	}

	C.SDL_RenderPresent(screen.renderer)

	return nil
}

func (screen *display) drawShortcuts(bounds image.Rectangle, mode shortcutMode) error {
	size := bounds.Size()
	pixels, changed := screen.shortcuts.paint(mode, size)

	if screen.stripSize != size || screen.stripTexture == nil {
		if screen.stripTexture != nil {
			C.SDL_DestroyTexture(screen.stripTexture)
		}

		screen.stripTexture = C.SDL_CreateTexture(screen.renderer, C.SDL_PIXELFORMAT_RGBA32, C.SDL_TEXTUREACCESS_STREAMING, C.int(size.X), C.int(size.Y))
		if screen.stripTexture == nil {
			return sdlError()
		}

		screen.stripSize = size
		changed = true
	}

	if changed && C.SDL_UpdateTexture(screen.stripTexture, nil, unsafe.Pointer(&pixels.Pix[0]), C.int(pixels.Stride)) != 0 {
		return sdlError()
	}

	dest := rect(bounds)
	if C.SDL_RenderCopy(screen.renderer, screen.stripTexture, nil, &dest) != 0 {
		return sdlError()
	}

	return nil
}

func (screen *display) isFullscreen() bool {
	return C.SDL_GetWindowFlags(screen.window)&C.SDL_WINDOW_FULLSCREEN != 0
}

func (screen *display) fullscreen() error {
	var flags C.Uint32

	if !screen.isFullscreen() {
		flags = C.SDL_WINDOW_FULLSCREEN_DESKTOP
	}

	if C.SDL_SetWindowFullscreen(screen.window, flags) != 0 {
		return sdlError()
	}

	return nil
}

func (view *viewer) event(input C.input) error {
	point := image.Pt(int(input.mouseX), int(input.mouseY))
	down := input.down != 0

	switch input.kind {
	case C.QUIT:
		return errQuit
	case C.RESET:
		return fmt.Errorf("graphics device reset, please reconnect")
	case C.FOCUS_LOST:
		view.focusLost = true
		view.pick.dragging = false

		return view.release()
	case C.FOCUS_GAINED:
		if !view.focusLost {
			return nil
		}

		view.focusLost = false
		if !view.selecting {
			return view.resetShift()
		}

		return nil
	case C.TEXT:
		if view.selecting || (!view.altGr.waiting && !view.pendingText.printable) {
			return nil
		}

		return view.committedText(C.GoString(&input.text[0]))
	case C.KEY:
		switch input.code {
		case C.SDLK_F11:
			if down && input.repeat == 0 {
				return view.fullscreen()
			}

			return nil
		case C.SDLK_F9:
			if down && input.repeat == 0 {
				view.snap()
			}

			return nil
		case C.SDLK_F8:
			if down && input.repeat == 0 {
				return view.selectMode(!view.selecting)
			}

			return nil
		case C.SDLK_ESCAPE:
			if view.selecting && down {
				return view.selectMode(false)
			}
		}

		if view.selecting {
			if down {
				return view.selectionKey(keysym(int(input.code)), input.repeat != 0)
			}

			return nil
		}

		if down && input.repeat != 0 && view.localRepeat(keysym(int(input.code))) {
			return nil
		}

		mods := modifiers{
			left:  input.mods&C.KMOD_LSHIFT != 0,
			right: input.mods&C.KMOD_RSHIFT != 0,
			caps:  input.mods&C.KMOD_CAPS != 0,
		}

		selector := input.code == C.SDLK_RALT || input.code == C.SDLK_MODE || input.scan == C.SDL_SCANCODE_RALT || input.scan == C.SDL_SCANCODE_MODE
		active := input.mods&(C.KMOD_RALT|C.KMOD_MODE) != 0
		printable := input.code >= 32 && input.code <= 0x10ffff && input.code != 127

		if input.code == C.SDLK_UNKNOWN {
			printable = input.scan >= C.SDL_SCANCODE_A && input.scan <= C.SDL_SCANCODE_SLASH || input.scan == C.SDL_SCANCODE_NONUSBACKSLASH
		}

		if down && printable && (active || view.altGr.held) {
			view.altGr.german = C.SDL_GetKeyFromScancode(C.SDL_SCANCODE_MINUS) == 'ß'
		}

		return view.handleKey(keyEvent{
			base:      keysym(int(input.code)),
			down:      down,
			selector:  selector,
			active:    active,
			printable: printable,
			mods:      mods,
		})
	case C.MOVE, C.BUTTON, C.WHEEL:
		placement := view.layout(view.source())
		if placement.dst.Empty() {
			return nil
		}

		if view.selecting {
			if input.kind == C.MOVE {
				view.pick.move(placement, point)
			}

			if input.kind == C.BUTTON && input.code == 1 {
				if down {
					if view.pick.begin(placement, point) {
						view.title(view.pick.title())
					}
				} else {
					view.finishSelection(placement, point)
				}
			}

			return nil
		}

		if input.kind == C.WHEEL {
			return view.wheel(placement, point, int(input.code))
		}

		button := 0

		if input.kind == C.BUTTON {
			button = int(input.code)
		}

		return view.mouse(placement, point, button, down)
	}

	return nil
}

func (view *viewer) poll() (bool, error) {
	redraw := false

	for range 128 {
		input := C.pollInput()
		if input.kind == C.NOTHING {
			break
		}

		if input.kind != C.MOVE || view.selecting {
			redraw = true
		}

		err := view.event(input)
		if err != nil {
			return false, err
		}
	}

	return redraw, nil
}

func (screen *display) freeCursor() {
	if screen.nativeCursor != nil {
		C.SDL_SetCursor(C.SDL_GetDefaultCursor())
		C.SDL_FreeCursor(screen.nativeCursor)
		screen.nativeCursor = nil
	}

	if screen.cursor != nil {
		C.SDL_DestroyTexture(screen.cursor)
		screen.cursor = nil
	}
}

func (view *viewer) loadCursor() error {
	view.freeCursor()

	shape := view.state.shape
	if shape == nil {
		return nil
	}

	width := C.int(shape.size.X)
	height := C.int(shape.size.Y)
	pixels := unsafe.Pointer(&shape.pixels[0])

	if view.localCursor || view.server.serverCursor {
		view.nativeCursor = C.makeCursor(pixels, width, height, C.int(shape.hot.X), C.int(shape.hot.Y))
		if view.nativeCursor != nil {
			return nil
		}
	}

	view.cursor = C.SDL_CreateTexture(view.renderer, C.SDL_PIXELFORMAT_BGRA32, C.SDL_TEXTUREACCESS_STATIC, width, height)
	if view.cursor == nil || C.SDL_SetTextureBlendMode(view.cursor, C.SDL_BLENDMODE_BLEND) != 0 {
		return sdlError()
	}

	if C.SDL_UpdateTexture(view.cursor, nil, pixels, 4*width) != 0 {
		return sdlError()
	}

	return nil
}

func (view *viewer) updateCursor(next *cursorShape) (bool, error) {
	shapeChanged := view.advanceCursor(next)
	if shapeChanged {
		err := view.loadCursor()
		if err != nil {
			return false, err
		}
	}

	remote := false
	changed := shapeChanged

	if (view.nativeCursor != nil || view.cursor != nil) && !view.selecting && C.SDL_GetMouseFocus() == view.window {
		var (
			left C.int
			top  C.int
		)

		C.SDL_GetMouseState(&left, &top)

		placement := view.layout(view.crop)
		if !placement.dst.Empty() {
			point := placement.pixel(image.Pt(int(left), int(top)))
			remote = point.In(placement.dst)

			if remote && point != view.pointer {
				view.pointer = point
				if view.cursor != nil {
					changed = true
				}
			}
		}
	}

	if remote != view.usingRemote || shapeChanged {
		view.usingRemote = remote
		hide := remote && view.cursor != nil

		if view.server.debugCursor {
			fmt.Printf("cursor: local pointer visible=%t remote shape active=%t\n", !hide, remote)
		}

		if hide {
			C.SDL_ShowCursor(C.SDL_DISABLE)
		} else {
			if remote {
				C.SDL_SetCursor(view.nativeCursor)
			} else {
				C.SDL_SetCursor(C.SDL_GetDefaultCursor())
			}

			C.SDL_ShowCursor(C.SDL_ENABLE)
		}

		changed = true
	}

	return changed, nil
}

func (screen *display) fitWindow(src image.Rectangle, limit sizeLimit) {
	if C.SDL_GetWindowFlags(screen.window)&(C.SDL_WINDOW_MAXIMIZED|C.SDL_WINDOW_MINIMIZED|C.SDL_WINDOW_FULLSCREEN) != 0 {
		return
	}

	window, output, textSize := screen.dimensions()

	if window.X <= 0 || window.Y <= 0 || output.X <= 0 || output.Y <= 0 {
		return
	}

	bounds := output

	if limit == defaultSize {
		bounds = image.Pt(defaultWidth*output.X/window.X, defaultHeight*output.Y/window.Y)
	}

	size := screen.shortcuts.windowSize(src, bounds, textSize)
	if size.X <= 0 || size.Y <= 0 {
		return
	}

	width := max(1, (size.X*window.X+output.X/2)/output.X)
	height := max(1, (size.Y*window.Y+output.Y/2)/output.Y)
	C.SDL_SetWindowSize(screen.window, C.int(width), C.int(height))
}

func (screen *display) mousePosition() image.Point {
	var (
		left C.int
		top  C.int
	)

	C.SDL_GetMouseState(&left, &top)

	return image.Pt(int(left), int(top))
}

func sdlError() error {
	return fmt.Errorf("SDL: %s", C.GoString(C.SDL_GetError()))
}

func rect(region image.Rectangle) C.SDL_Rect {
	return C.SDL_Rect{x: C.int(region.Min.X), y: C.int(region.Min.Y), w: C.int(region.Dx()), h: C.int(region.Dy())}
}

// Printable SDL key codes already match Latin-1 X keysyms.
func keysym(code int) uint32 {
	if (code >= 32 && code <= 126) || (code >= 160 && code <= 255) {
		return uint32(code)
	}

	if code >= C.SDLK_F1 && code <= C.SDLK_F12 {
		return uint32(0xffbe + code - C.SDLK_F1)
	}

	if code >= C.SDLK_KP_1 && code <= C.SDLK_KP_9 {
		return uint32(0xffb1 + code - C.SDLK_KP_1)
	}

	return specialKeys[code]
}
