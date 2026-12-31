<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/banner.svg">
  <source media="(prefers-color-scheme: light)" srcset=".github/banner-light.svg">
  <img alt="pane VNC viewer - a blue crop selection frames the name over a mountain lake wallpaper" src=".github/banner-light.svg">
</picture>

A VNC viewer for Windows and Linux built for viewing a remote desktop or a cropped region of it, with a graphical connection launcher, built-in SSH tunneling, and interactive crop selection.

## Features

- **Connection launcher**: Run `pane` without arguments (or with `--gui`) to manage saved connection profiles in `~/.config/pane.yml`, autocomplete SSH hosts from `~/.ssh/config`, detect remote monitor layouts, adjust crops on a preview diagram, and copy the equivalent CLI command. Credentials are never stored on disk.
- **Interactive crop selection**: Press `F8` (or start with `--select`) to pick a region directly on the remote desktop with a pixel magnifier lens, single-pixel arrow adjustments, and corner switching.
- **SSH tunneling**: Connect over SSH using either the built-in Go SSH client (`embedded`, reading `~/.ssh/config` and `~/.ssh/known_hosts` with optional post-quantum ML-KEM-768/X25519 key exchange via `--require-hybrid`) or system OpenSSH (`system`, including `ProxyJump` and custom `-F` configs).
- **Cursor modes**: Render remote cursor shapes in the viewer (`software`) or with the system pointer (`local`). Both fall back to the default pointer when there is no shape. In `server` mode the server draws the cursor into the framebuffer and Pane marks the pointer position with a small dot.
- **Native viewer backends**: Uses Win32 on Windows and SDL2 on Linux, supporting RFB 3.3, 3.7, and 3.8 with classic VNC password or no authentication, Hextile and Raw encodings, and TightVNC / ExtendedDesktopSize multi-monitor geometry detection.

## Screenshots

### Viewer

![Viewer window displaying a cropped 2560x1080 region with the top shortcut strip](.github/viewer.png)

### Launcher

| Connection | Display | Advanced |
| :---: | :---: | :---: |
| ![Launcher Connection tab showing SSH tunnel and VNC address settings](.github/gui_1.png) | ![Launcher Display tab showing the interactive multi-monitor crop diagram](.github/gui_2.png) | ![Launcher Advanced tab showing framebuffer update and diagnostic options](.github/gui_3.png) |

## Installation

Download a prebuilt binary for Windows or Linux from [GitHub Releases](https://github.com/coalaura/pane/releases).

On Linux, the viewer requires the SDL2 runtime library (`libSDL2`).

### Building from source

Requires Go 1.27 or newer. Linux builds also need Git, SDL2 and Gio's desktop development libraries (see the [release workflow](.github/workflows/release.yml) for Ubuntu packages).

```sh
git clone https://github.com/coalaura/pane.git
cd pane
sh build-linux.sh
```

On Linux, `sh build-linux.sh` and `sh build-linux.sh test` apply `patches/gio-wayland-cursor.patch` to a temporary copy of the Gio version pinned in `go.mod`. On Windows, use `go build .`.

## Usage

### Launcher

Start the graphical launcher by running `pane` with no arguments or passing `--gui`. The Windows release opens the launcher without a console window. Launcher diagnostics are appended to `~/.local/pane.log`.

```sh
pane
```

### Command line

```sh
pane [flags] [host:port]
```

If `host:port` is omitted when flags are given, `pane` connects to `127.0.0.1:5900`.

The Windows release attaches to the calling console in command-line mode. To make an interactive shell wait for `pane.exe` (for example, when entering a password), use `start /wait pane.exe ...` in Command Prompt or `Start-Process .\pane.exe -NoNewWindow -Wait -ArgumentList '...'` in PowerShell.

```sh
# Connect directly to a VNC server
pane 192.168.1.50:5900

# Tunnel over SSH to a VNC server listening on the remote host's loopback
pane --ssh myserver 127.0.0.1:5900

# View a specific 1920x1080 region offset to the second monitor
pane --ssh myserver --crop 1920x1080+1920+0 127.0.0.1:5900

# Connect and immediately pick a crop region interactively
pane --ssh myserver --select 127.0.0.1:5900

# Require ML-KEM-768/X25519 hybrid key exchange with the embedded SSH client
pane --ssh user@host --require-hybrid 127.0.0.1:5900
```

## CLI Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--ssh <host>` | | SSH host alias or `user@host` (the VNC address is dialed from that host) |
| `--ssh-backend <mode>` | `embedded` | SSH backend: `embedded` or `system` (OpenSSH). Defaults to `system` when `--ssh-config` is set |
| `--ssh-config <file>` | | Optional OpenSSH config file (`-F`); requires `--ssh` and `system` backend |
| `--require-hybrid` | `false` | Require ML-KEM-768/X25519 SSH key exchange (`embedded` backend only) |
| `--crop <WxH+X+Y>` | | Display a cropped region in combined desktop pixels |
| `--select` | `false` | Start in interactive crop selection mode |
| `--cursor <mode>` | `software` | Cursor mode: `software` (draw the remote shape), `local` (system cursor with remote shape), or `server` (desktop pixels with a hotspot marker) |
| `--full-updates` | `false` | Request updates for the entire desktop while keeping the display crop (uses more bandwidth) |
| `--invert-scroll` | `false` | Reverse mouse wheel scroll direction |
| `--debug-cursor` | `false` | Log cursor shapes and local cursor visibility |
| `--scale <mode>` | `contain` | Aspect-preserving scale mode (`contain`) |

## Viewer Shortcuts

A compact shortcut strip is shown at the top of the viewer window and updates for the active mode.

### Viewing

| Key | Action |
| --- | --- |
| `F8` | Enter crop selection mode |
| `F9` | Fit window to the current view |
| `F11` | Toggle fullscreen |

### Crop Selection

| Input | Action |
| --- | --- |
| Drag | Select a region |
| `Arrow keys` | Adjust the active corner by 1 pixel |
| `Tab` | Switch between the two corners while reviewing |
| `Enter` | Apply crop (minimum 5x5 pixels) |
| `Esc` | Cancel selection |

## License

`pane` is licensed under the GNU General Public License v3.0. See [LICENSE](LICENSE) for details.
