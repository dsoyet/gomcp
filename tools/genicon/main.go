package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
)

// Overlay a green connection indicator on each PNG in the application ICO.
func main() {
	if len(os.Args) != 3 {
		panic("usage: genicon input.ico output.ico")
	}
	src, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	le := binary.LittleEndian
	end := 6 + 16*int(le.Uint16(src[4:]))
	dst := bytes.Clone(src[:end])
	for i := 6; i < end; i += 16 {
		icon, err := png.Decode(bytes.NewReader(src[le.Uint32(src[i+12:]):]))
		if err != nil {
			panic(err)
		}
		img := image.NewNRGBA(icon.Bounds())
		draw.Draw(img, img.Bounds(), icon, image.Point{}, draw.Src)
		n := img.Bounds().Dx()
		for y := 0; y < n; y++ {
			for x := 0; x < n; x++ {
				dx, dy := 10*x+5-8*n, 10*y+5-8*n
				d := dx*dx + dy*dy
				if d <= 4*n*n {
					c := color.NRGBA{255, 255, 255, 255}
					if 4*d <= 9*n*n {
						c = color.NRGBA{0, 170, 70, 255}
					}
					img.SetNRGBA(x, y, c)
				}
			}
		}
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			panic(err)
		}
		le.PutUint32(dst[i+8:], uint32(b.Len()))
		le.PutUint32(dst[i+12:], uint32(len(dst)))
		dst = append(dst, b.Bytes()...)
	}
	if err := os.WriteFile(os.Args[2], dst, 0644); err != nil {
		panic(err)
	}
}
