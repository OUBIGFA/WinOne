// Command icon derives Windows icons from the shared project logo.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"

	"golang.org/x/image/draw"
)

func main() {
	source := flag.String("source", "internal/branding/logo.png", "source PNG")
	output := flag.String("out", "internal/branding/icon.ico", "output icon")
	pngDirectory := flag.String("png-dir", "", "optional directory for standard PNG sizes")
	nativePNG := flag.String("native-png", "", "optional 128-pixel native UI logo")
	flag.Parse()
	f, err := os.Open(*source)
	if err != nil {
		panic(err)
	}
	img, err := png.Decode(f)
	f.Close()
	if err != nil {
		panic(err)
	}
	sizes := []int{16, 20, 24, 32, 40, 48, 64, 96, 128, 192, 256}
	data := make([]byte, 6+16*len(sizes))
	binary.LittleEndian.PutUint16(data[2:], 1)
	binary.LittleEndian.PutUint16(data[4:], uint16(len(sizes)))
	for i, size := range sizes {
		var payload bytes.Buffer
		if err := png.Encode(&payload, resize(img, size)); err != nil {
			panic(err)
		}
		entry := data[6+i*16 : 6+(i+1)*16]
		entry[0], entry[1] = byte(size), byte(size) // ICO encodes 256 as zero.
		binary.LittleEndian.PutUint16(entry[4:], 1)
		binary.LittleEndian.PutUint16(entry[6:], 32)
		binary.LittleEndian.PutUint32(entry[8:], uint32(payload.Len()))
		binary.LittleEndian.PutUint32(entry[12:], uint32(len(data)))
		data = append(data, payload.Bytes()...)
	}
	if err := writeFile(*output, data); err != nil {
		panic(err)
	}
	if *pngDirectory != "" {
		if err := os.MkdirAll(*pngDirectory, 0755); err != nil {
			panic(err)
		}
		for _, size := range append(sizes, 512, 1024) {
			var payload bytes.Buffer
			if err := png.Encode(&payload, resize(img, size)); err != nil {
				panic(err)
			}
			if err := writeFile(filepath.Join(*pngDirectory, fmt.Sprintf("winone-%d.png", size)), payload.Bytes()); err != nil {
				panic(err)
			}
		}
	}
	if *nativePNG != "" {
		var payload bytes.Buffer
		if err := png.Encode(&payload, resize(img, 128)); err != nil {
			panic(err)
		}
		if err := writeFile(*nativePNG, payload.Bytes()); err != nil {
			panic(err)
		}
	}
}

// Resample premultiplied pixels for smooth transparent edges, including exports
// larger than the master. Fit the complete canvas without stretching or cropping.
func resize(src image.Image, size int) *image.RGBA {
	b := src.Bounds()
	w, h := size, size
	if b.Dx() > b.Dy() {
		h = max(1, size*b.Dy()/b.Dx())
	} else {
		w = max(1, size*b.Dx()/b.Dy())
	}
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	fit := image.Rect((size-w)/2, (size-h)/2, (size-w)/2+w, (size-h)/2+h)
	draw.CatmullRom.Scale(dst, fit, src, b, draw.Src, nil)
	return dst
}

// Standalone build entries share these assets. Preserve unchanged files so
// repeat preparation does not invalidate caches or truncate a reader's input.
func writeFile(path string, data []byte) error {
	current, err := os.ReadFile(path)
	if err == nil && bytes.Equal(current, data) {
		return nil
	}
	return os.WriteFile(path, data, 0644)
}
