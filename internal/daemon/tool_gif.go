package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/color/palette"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/cleotev/browser_agent/internal/paths"
	"github.com/cleotev/browser_agent/internal/proto"
)

// record_gif (spec 17.5, record_gif, items 1 to 7; D26, D27, D28, AM41, AM47, AM48). The
// extension takes one JPEG frame at the end of each call on a recording tab, and sends
// all frames with the response of stop. The daemon writes them as one GIF under the
// state folder and gives the model only the path and the counts, so no frame reaches
// the client, the audit log, or the mask of the sent secrets.

const (
	toolRecordGIF = "record_gif"
	maxGIFFrames  = 200     // D26, and maxItems of fields_record_gif.
	maxFrameSide  = 4096    // A larger frame is a bad response, so a bad answer cannot take the memory of the draw.
	gifDelay      = 100     // The time of each frame, in 1/100 s.
	maxGIFNames   = 100     // <base>.gif, then <base>-2.gif to <base>-100.gif.
	colorCacheCap = 1 << 16 // At this size of its color cache, a frame goes on with draw.Draw.
)

// errBadFrame is a frame that is not a JPEG, or that has a side over maxFrameSide.
var errBadFrame = errors.New("record_gif: a frame is not a JPEG of the allowed size")

func init() { toolOverrides[toolRecordGIF] = (*Daemon).recordGIF }

// gifInner is the inner result of a stop: the header keys as they came, and the frames.
// saveGIF puts it back with no result, only the header keys: readSuccess takes the
// result of the outcome in place of the inner one, so the frames there would only make
// it decode up to 40 MB again.
type gifInner struct {
	TabID  json.RawMessage      `json:"tab_id,omitempty"`
	Page   json.RawMessage      `json:"page,omitempty"`
	Result *proto.RecordGIFStop `json:"result,omitempty"`
}

// gifResult is the result of a stop for the model (D27): the path of the file, which a
// stop with no frame does not have (plan 7.2, failure 6), and the counts.
type gifResult struct {
	Path    string `json:"path,omitempty"`
	Frames  int    `json:"frames"`
	Skipped int    `json:"skipped"`
}

// recordGIF is the handler of record_gif. Both ops go to the extension through forward:
// callTab, so a tab in the blocked set sends nothing, and sendWithPrompt, so a site
// prompt of start gets the prompt wait (AM48). The result of start passes as it is. The
// result of stop becomes a GIF file (saveGIF). The encode runs after the response, so
// the request limit does not hold it, and it does not stop for a cancelled call: the
// extension has already ended the recording.
func (d *Daemon) recordGIF(ctx context.Context, args checkedArgs, req *mcp.CallToolRequest) toolOutcome {
	out := d.forward(ctx, args, req)
	var call proto.RecordGIFArgs
	_ = json.Unmarshal(args.Raw, &call) // checkArgs passed it.
	if call.Op != "stop" {
		return out
	}
	return d.saveGIF(out, *args.TabID) // tab_id is required.
}

// saveGIF returns the outcome of a stop of tab, with the frames of its response in a GIF
// file. A failure, not_recording too, a held answer, and a prompt outcome pass as they
// are. A frame list that breaks the contract, more than maxGIFFrames frames, or a frame
// that is not a JPEG of the allowed size is a bad response. A stop with no frame writes
// no file. A failure of the folder, the encode, or the write gives gifWriteFailed, and
// the daemon log has its cause.
func (d *Daemon) saveGIF(o toolOutcome, tab int) toolOutcome {
	env := o.Reply.Envelope
	if env.OK == nil || !*env.OK || o.Result != nil {
		return o
	}
	var inner gifInner
	if json.Unmarshal(env.Result, &inner) != nil || inner.Result == nil || inner.Result.Frames == nil ||
		len(inner.Result.Frames) > maxGIFFrames || inner.Result.Skipped < 0 {
		return toolOutcome{Reply: badReply(o.Reply)}
	}
	reply := o.Reply
	reply.Envelope.Result, _ = proto.EncodeValue(gifInner{TabID: inner.TabID, Page: inner.Page}) // Values of a decode always encode.
	frames := inner.Result.Frames
	result := gifResult{Frames: len(frames), Skipped: inner.Result.Skipped}
	if len(frames) > 0 {
		data, err := encodeGIF(frames)
		if errors.Is(err, errBadFrame) {
			return toolOutcome{Reply: badReply(reply)} // Not o.Reply, which holds the frames as they came.
		}
		if err == nil {
			result.Path, err = writeRecording(tab, data)
		}
		if err != nil {
			d.logf("record_gif: %v", err)
			return toolOutcome{Reply: errorReply(reply, gifWriteFailed())}
		}
	}
	raw, _ := proto.EncodeValue(result) // These values always encode.
	return toolOutcome{Reply: reply, Result: raw}
}

// gifWriteFailed is the refusal of a stop whose GIF did not reach its file. It names no
// path (section 17, Refusal text).
func gifWriteFailed() proto.Error {
	return proto.MustError(proto.CodeCDPError, "LBA could not write the GIF file.",
		"Call record_gif with op start to record again. If it fails again, tell the user.", proto.SourceBuiltin)
}

// encodeGIF returns the GIF of frames: one image for each frame in its order, each shown
// for gifDelay, played once, in the size of the largest frame. It returns errBadFrame if
// a frame is not a JPEG of the allowed size.
func encodeGIF(frames [][]byte) ([]byte, error) {
	images, err := palettedFrames(frames)
	if err != nil {
		return nil, err
	}
	return encodePaletted(images)
}

// palettedFrames returns the image of each frame (paletted), in the order of frames. The
// frames go to GOMAXPROCS goroutines at most, and each goroutine writes only the slots of
// the frames that it took. It clears each slot of frames that it drew.
func palettedFrames(frames [][]byte) ([]*image.Paletted, error) {
	n := len(frames)
	images := make([]*image.Paletted, n)
	errs := make([]error, n)
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), n) {
		wg.Go(func() {
			for i := int(next.Add(1) - 1); i < n; i = int(next.Add(1) - 1) {
				images[i], errs[i] = paletted(frames[i])
				// No caller reads frames after this call, so the JPEG of a drawn frame can be
				// collected while the others are drawn.
				frames[i] = nil
			}
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return images, nil
}

// encodePaletted returns the GIF of images, which have palette.Plan9.
func encodePaletted(images []*image.Paletted) ([]byte, error) {
	// An empty Config takes the size of the first frame, and a larger later frame then
	// fails. A Config palette that is the palette of the frames gives one global color
	// table. Each frame clears its area when the next one comes, so a frame smaller than
	// the one before it, after a resize of the view, shows no part of the frame before.
	g := &gif.GIF{Image: images, Delay: make([]int, len(images)), Disposal: make([]byte, len(images)), LoopCount: -1,
		Config: image.Config{ColorModel: color.Palette(palette.Plan9)}}
	for i, p := range images {
		g.Delay[i] = gifDelay
		g.Disposal[i] = gif.DisposalBackground
		g.Config.Width, g.Config.Height = max(g.Config.Width, p.Rect.Dx()), max(g.Config.Height, p.Rect.Dy())
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		return nil, fmt.Errorf("encode: %w", err)
	}
	return buf.Bytes(), nil
}

// paletted returns the JPEG frame as an image in palette.Plan9 with no dithering. Each
// pixel gets the index that draw.Draw(p, p.Bounds(), src, b.Min, draw.Src) gives it:
// drawPaletted runs the nearest search of color.Palette.Index on the RGBA value of the
// pixel ("A batch version of this computation is in image/draw/draw.go"), so the index of
// a value is the same for each pixel, and a cache of the frame keeps it.
// TestPalettedEqualsDrawSrc proves the sameness. When the cache holds colorCacheCap
// values, draw.Draw draws the rest of the rows: a frame of that many colors, such as a
// photo, gains nothing from a map, and the memory of the cache stays bounded.
func paletted(frame []byte) (*image.Paletted, error) {
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(frame))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > maxFrameSide || cfg.Height > maxFrameSide {
		return nil, errBadFrame
	}
	src, err := jpeg.Decode(bytes.NewReader(frame))
	if err != nil {
		return nil, errBadFrame
	}
	b := src.Bounds()
	p := image.NewPaletted(image.Rect(0, 0, b.Dx(), b.Dy()), palette.Plan9)
	rgba := func(x, y int) (uint32, uint32, uint32, uint32) { return src.At(x, y).RGBA() }
	if ycc, ok := src.(*image.YCbCr); ok { // As drawPaletted: no color.Color value for each pixel.
		rgba = func(x, y int) (uint32, uint32, uint32, uint32) { return ycc.YCbCrAt(x, y).RGBA() }
	}
	cache := make(map[uint64]uint8)
	for y := range b.Dy() {
		if len(cache) >= colorCacheCap {
			draw.Draw(p, image.Rect(0, y, b.Dx(), b.Dy()), src, image.Pt(b.Min.X, b.Min.Y+y), draw.Src)
			break
		}
		row := p.Pix[y*p.Stride : y*p.Stride+b.Dx()]
		for x := range row {
			r, g, bl, a := rgba(b.Min.X+x, b.Min.Y+y)
			key := uint64(r)<<48 | uint64(g)<<32 | uint64(bl)<<16 | uint64(a)
			index, ok := cache[key]
			if !ok {
				index = uint8(p.Palette.Index(color.RGBA64{R: uint16(r), G: uint16(g), B: uint16(bl), A: uint16(a)}))
				cache[key] = index
			}
			row[x] = index
		}
	}
	return p, nil
}

// writeRecording writes data as the GIF of tab in the recordings folder, which it makes
// with mode 0700 and checks as each folder of LBA (paths.EnsureDir). It returns the path.
func writeRecording(tab int, data []byte) (string, error) {
	dir, err := paths.RecordingsDir()
	if err != nil {
		return "", err
	}
	if err := paths.EnsureDir(dir); err != nil {
		return "", err
	}
	return writeGIF(dir, tab, time.Now(), data)
}

// writeGIF writes data to a new file of dir with mode 0600 and returns its path. The name
// is <UTC time>-tab<id>.gif, or with -2 to -maxGIFNames before .gif when that name is
// taken. O_EXCL never opens a file that exists, so a file of an earlier stop keeps its
// bytes. A failed write removes the file that this call made, and no other.
func writeGIF(dir string, tab int, now time.Time, data []byte) (string, error) {
	base := now.UTC().Format("20060102T150405Z") + "-tab" + strconv.Itoa(tab)
	for n := 1; n <= maxGIFNames; n++ {
		name := base + ".gif"
		if n > 1 {
			name = base + "-" + strconv.Itoa(n) + ".gif"
		}
		path := filepath.Join(dir, name)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(data)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(path) // The error that the call returns is the one of the write.
			return "", err
		}
		return path, nil
	}
	return "", fmt.Errorf("the names %s.gif to %s-%d.gif in %s are taken", base, base, maxGIFNames, dir)
}
