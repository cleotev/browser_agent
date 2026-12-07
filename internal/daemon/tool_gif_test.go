package daemon

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/color/palette"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// jpegOf returns img as a JPEG of quality 60, the quality of a frame of record_gif.
func jpegOf(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 60}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// solidJPEG returns a JPEG of w by h pixels of one color.
func solidJPEG(t *testing.T, c color.Color, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	return jpegOf(t, img)
}

// pageImage is frame i of a page: white, a gray bar, dark lines of text that change
// length, and a colored box that moves.
func pageImage(i int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 800, 600))
	fill := func(r image.Rectangle, c color.RGBA) { draw.Draw(img, r, image.NewUniform(c), image.Point{}, draw.Src) }
	fill(img.Bounds(), color.RGBA{255, 255, 255, 255})
	fill(image.Rect(0, 0, 800, 60), color.RGBA{230, 230, 230, 255})
	for k := range 12 {
		fill(image.Rect(40, 100+k*30, 340+(k*37+i*11)%400, 112+k*30), color.RGBA{30, 30, 30, 255})
	}
	boxes := []color.RGBA{{183, 28, 28, 255}, {27, 94, 32, 255}, {13, 71, 161, 255}}
	fill(image.Rect(400+i%5*40, 300, 760, 560), boxes[i%3])
	return img
}

// gradientImage is frame i of a color gradient: each pixel has another color than the
// pixels next to it, and a decoded frame has some tens of thousands of colors.
func gradientImage(i int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 800, 600))
	for y := range 600 {
		for x := range 800 {
			o := img.PixOffset(x, y)
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = uint8(x+i), uint8(y*2), uint8((x^y)+i*3), 255
		}
	}
	return img
}

// randomImage is w by h pixels of random colors, so a decoded frame has more colors than
// colorCacheCap and paletted draws the rest of its rows with draw.Draw.
func randomImage(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	s := uint32(2463534242)
	for o := 0; o < len(img.Pix); o += 4 {
		s ^= s << 13
		s ^= s >> 17
		s ^= s << 5
		img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = uint8(s), uint8(s>>8), uint8(s>>16), 255
	}
	return img
}

// TestEncodeGIF200Frames is the measure of AM48: the encode of 200 frames of 800 by 600
// pixels at JPEG quality 60, of 8 frames in turn, each decoded and drawn on its own. The
// page frames have few colors, and the gradient frames have many, below colorCacheCap.
// The log line is the record of spec 17.5.
func TestEncodeGIF200Frames(t *testing.T) {
	for _, tt := range []struct {
		name  string
		image func(int) image.Image
	}{{"page", pageImage}, {"gradient", gradientImage}} {
		t.Run(tt.name, func(t *testing.T) {
			var distinct [][]byte
			for i := range 8 {
				distinct = append(distinct, jpegOf(t, tt.image(i)))
			}
			frames := make([][]byte, maxGIFFrames)
			for i := range frames {
				frames[i] = distinct[i%len(distinct)]
			}
			start := time.Now()
			images, err := palettedFrames(frames)
			if err != nil {
				t.Fatal(err)
			}
			drawn := time.Now()
			data, err := encodePaletted(images)
			if err != nil {
				t.Fatal(err)
			}
			end := time.Now()
			t.Logf("content=%s frames=%d size=800x600 workers=%d decode+draw=%v encode=%v total=%v gif_bytes=%d",
				tt.name, len(frames), min(runtime.GOMAXPROCS(0), len(frames)), drawn.Sub(start).Round(time.Millisecond),
				end.Sub(drawn).Round(time.Millisecond), end.Sub(start).Round(time.Millisecond), len(data))
			cfg, err := gif.DecodeConfig(bytes.NewReader(data))
			if err != nil || cfg.Width != 800 || cfg.Height != 600 || !bytes.HasPrefix(data, []byte("GIF89a")) {
				t.Errorf("config = %+v, %v", cfg, err)
			}
		})
	}
}

// TestPalettedEqualsDrawSrc proves the color cache of paletted: on a page, on a gradient,
// and on random colors past colorCacheCap, where draw.Draw draws the rest of the rows, it
// gives each pixel the index of draw.Draw with draw.Src onto palette.Plan9, with no
// dithering.
func TestPalettedEqualsDrawSrc(t *testing.T) {
	for _, tt := range []struct {
		name  string
		image image.Image
		past  bool // The frame has more colors than colorCacheCap.
	}{{"page", pageImage(3), false}, {"gradient", gradientImage(3), false}, {"random", randomImage(400, 300), true}} {
		t.Run(tt.name, func(t *testing.T) {
			frame := jpegOf(t, tt.image)
			src, err := jpeg.Decode(bytes.NewReader(frame))
			if err != nil {
				t.Fatal(err)
			}
			b := src.Bounds()
			colors := map[color.Color]bool{}
			for y := b.Min.Y; y < b.Max.Y; y++ {
				for x := b.Min.X; x < b.Max.X; x++ {
					colors[src.At(x, y)] = true
				}
			}
			if past := len(colors) > colorCacheCap; past != tt.past {
				t.Fatalf("the frame has %d colors, so it does not test what its row says", len(colors))
			}
			want := image.NewPaletted(image.Rect(0, 0, b.Dx(), b.Dy()), palette.Plan9)
			draw.Draw(want, want.Bounds(), src, b.Min, draw.Src)
			got, err := paletted(frame)
			if err != nil {
				t.Fatal(err)
			}
			if got.Rect != want.Rect || got.Stride != want.Stride || !bytes.Equal(got.Pix, want.Pix) {
				t.Errorf("paletted differs from draw.Draw: rect %v and %v", got.Rect, want.Rect)
			}
		})
	}
}

// TestEncodeGIFLargerLaterFrame: frames of other sizes, the largest in the middle, give a
// GIF of the largest size with each frame in its order, each shown for 1 second, played
// once.
func TestEncodeGIFLargerLaterFrame(t *testing.T) {
	colors := []color.RGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}}
	frames := [][]byte{solidJPEG(t, colors[0], 400, 300), solidJPEG(t, colors[1], 800, 600), solidJPEG(t, colors[2], 200, 100)}
	data, err := encodeGIF(frames)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if g.Config.Width != 800 || g.Config.Height != 600 || len(g.Image) != 3 || g.LoopCount != -1 {
		t.Fatalf("config %dx%d, %d images, loop count %d", g.Config.Width, g.Config.Height, len(g.Image), g.LoopCount)
	}
	sizes := []image.Point{{400, 300}, {800, 600}, {200, 100}}
	for i, img := range g.Image {
		if img.Rect.Size() != sizes[i] || g.Delay[i] != gifDelay {
			t.Errorf("image %d: size %v, delay %d", i, img.Rect.Size(), g.Delay[i])
		}
		wantColor(t, i, img.At(0, 0), colors[i])
	}
}

// wantColor fails unless c has the strongest channel of want.
func wantColor(t *testing.T, i int, c color.Color, want color.RGBA) {
	t.Helper()
	r, g, b, _ := c.RGBA()
	var ok bool
	switch {
	case want.R == 255:
		ok = r > g && r > b
	case want.G == 255:
		ok = g > r && g > b
	default:
		ok = b > r && b > g
	}
	if !ok {
		t.Errorf("image %d: pixel (0,0) is %v, want the color of %v", i, c, want)
	}
}

// TestEncodeGIFBadFrame: a frame that is not a JPEG, a cut JPEG, and a JPEG with a side
// over maxFrameSide each give errBadFrame, also after good frames.
func TestEncodeGIFBadFrame(t *testing.T) {
	var pngFrame bytes.Buffer
	if err := png.Encode(&pngFrame, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	good := solidJPEG(t, color.White, 8, 8)
	for _, tt := range []struct {
		name  string
		frame []byte
	}{
		{"empty", []byte{}},
		{"cut JPEG", []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10}}, // The bytes of the base64 /9j/4AAQ.
		{"PNG", pngFrame.Bytes()},
		{"wide", solidJPEG(t, color.White, maxFrameSide+1, 1)},
		{"tall", solidJPEG(t, color.White, 1, maxFrameSide+1)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, frames := range [][][]byte{{tt.frame}, {good, good, tt.frame}} {
				if data, err := encodeGIF(frames); !errors.Is(err, errBadFrame) || data != nil {
					t.Errorf("%d frames: %d bytes, error %v, want errBadFrame", len(frames), len(data), err)
				}
			}
		})
	}
}

// TestWriteGIFNames: three writes of one tab in one second get the names <time>-tab12.gif,
// then -2 and -3 before .gif, each with mode 0600 and its own bytes, so the file of an
// earlier write keeps its bytes. With each name to -100 taken, the write fails and makes
// no file.
func TestWriteGIFNames(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 3, 15, 4, 5, 0, time.FixedZone("PST", -8*60*60))
	for i, name := range []string{"20261203T230405Z-tab12.gif", "20261203T230405Z-tab12-2.gif", "20261203T230405Z-tab12-3.gif"} {
		path, err := writeGIF(dir, 12, now, []byte{byte(i)})
		if err != nil {
			t.Fatal(err)
		}
		if path != filepath.Join(dir, name) {
			t.Errorf("write %d: path %s, want %s", i, path, name)
		}
	}
	for i, name := range []string{"20261203T230405Z-tab12.gif", "20261203T230405Z-tab12-2.gif", "20261203T230405Z-tab12-3.gif"} {
		path := filepath.Join(dir, name)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		fi, err := os.Lstat(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(data, []byte{byte(i)}) || fi.Mode() != 0o600 {
			t.Errorf("%s: bytes %v, mode %v", name, data, fi.Mode())
		}
	}

	full := t.TempDir()
	for n := 1; n <= maxGIFNames; n++ {
		if _, err := writeGIF(full, 7, now, nil); err != nil {
			t.Fatal(err)
		}
	}
	if path, err := writeGIF(full, 7, now, nil); err == nil {
		t.Errorf("write %d made %s", maxGIFNames+1, path)
	}
	if entries, err := os.ReadDir(full); err != nil || len(entries) != maxGIFNames {
		t.Errorf("%d files, %v, want %d", len(entries), err, maxGIFNames)
	}
}
