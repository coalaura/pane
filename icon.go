package main

//go:generate go run github.com/akavel/rsrc@v0.10.2 -ico pane.ico -arch amd64 -o pane_windows_amd64.syso
//go:generate go run github.com/akavel/rsrc@v0.10.2 -ico pane.ico -arch arm64 -o pane_windows_arm64.syso
//go:generate go run github.com/akavel/rsrc@v0.10.2 -ico pane.ico -arch 386 -o pane_windows_386.syso

import "image"

func logo(ctx contextUI) dims {
	size := ctx.Dp(28)

	panels := []image.Rectangle{image.Rect(1, 2, 11, 26), image.Rect(14, 2, 27, 12), image.Rect(14, 15, 27, 26)}

	for _, rect := range panels {
		tint := accent

		if rect.Min.Y > 2 {
			tint = rgb(0x5075b8)
		}

		block(ctx, image.Rectangle{Min: rect.Min.Mul(size).Div(28), Max: rect.Max.Mul(size).Div(28)}, tint)
	}

	return dims{Size: image.Pt(size, size)}
}
