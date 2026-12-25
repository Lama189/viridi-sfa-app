package catalog

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/gen2brain/h265/heic"
)

func decodeResult(t *testing.T, data []byte) (image.Image, image.Image) {
	t.Helper()
	prepared, thumb, _, _, err := processImage(data, "")
	if err != nil {
		t.Fatalf("processImage: %v", err)
	}
	img, err := jpeg.Decode(bytes.NewReader(prepared))
	if err != nil {
		t.Fatal(err)
	}
	small, err := jpeg.Decode(bytes.NewReader(thumb))
	if err != nil {
		t.Fatal(err)
	}
	return img, small
}

func TestProcessImageAppliesExifOrientation(t *testing.T) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 80, 40)), nil); err != nil {
		t.Fatal(err)
	}
	// APP1 segment with a single EXIF tag: orientation 6, rotated by 90 degrees.
	exif := []byte("\xff\xe1\x00\x22Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00")
	data := append(append([]byte{0xff, 0xd8}, exif...), buf.Bytes()[2:]...)
	img, thumb := decodeResult(t, data)
	if img.Bounds().Dx() != 40 || img.Bounds().Dy() != 80 {
		t.Fatalf("expected a rotated 40x80 image, got %v", img.Bounds())
	}
	if thumb.Bounds().Dx() != 256 || thumb.Bounds().Dy() != 256 {
		t.Fatalf("expected a 256x256 thumbnail, got %v", thumb.Bounds())
	}
}

func TestProcessImageFillsTransparencyWithWhite(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	img, _ := decodeResult(t, buf.Bytes())
	if g := color.GrayModel.Convert(img.At(8, 8)).(color.Gray); g.Y < 250 {
		t.Fatalf("expected a white background, got %v", g)
	}
}

func TestProcessImageAcceptsWebPAndHEIC(t *testing.T) {
	webp, err := base64.StdEncoding.DecodeString("UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA==")
	if err != nil {
		t.Fatal(err)
	}
	decodeResult(t, webp)

	var buf bytes.Buffer
	if err := heic.Encode(&buf, image.NewGray(image.Rect(0, 0, 64, 32)), heic.EncodeOptions{Quality: 60}); err != nil {
		t.Fatal(err)
	}
	if img, _ := decodeResult(t, rotateHEIC(t, buf.Bytes())); img.Bounds().Dx() != 32 || img.Bounds().Dy() != 64 {
		t.Fatalf("expected a rotated 32x64 image, got %v", img.Bounds())
	}
	if img, _ := decodeResult(t, buf.Bytes()); img.Bounds().Dx() != 64 || img.Bounds().Dy() != 32 {
		t.Fatalf("unexpected HEIC size %v", img.Bounds())
	}
}

// rotateHEIC adds an irot property (90 degrees) to a file with one primary image.
func rotateHEIC(t *testing.T, src []byte) []byte {
	t.Helper()
	data := append([]byte(nil), src...)
	u32 := func(at int) int { return int(binary.BigEndian.Uint32(data[at:])) }
	grow := func(at, n int) { binary.BigEndian.PutUint32(data[at:], uint32(u32(at)+n)) }
	box := func(name string) int {
		i := bytes.Index(data, []byte(name))
		if i < 4 {
			t.Fatalf("box %s not found", name)
		}
		return i - 4
	}
	insert := func(at int, b []byte) {
		data = append(data[:at], append(append([]byte(nil), b...), data[at:]...)...)
	}

	ipco := box("ipco")
	index, end := 1, ipco+u32(ipco)
	for at := ipco + 8; at < end; at += u32(at) {
		index++
	}
	irot := []byte{0, 0, 0, 9, 'i', 'r', 'o', 't', 1}
	insert(end, irot)
	for _, name := range []string{"meta", "iprp", "ipco"} {
		grow(box(name), len(irot))
	}

	ipma := box("ipma")
	count := ipma + 18
	insert(count+1+int(data[count]), []byte{0x80 | byte(index)})
	data[count]++
	for _, name := range []string{"meta", "iprp", "ipma"} {
		grow(box(name), 1)
	}

	shift := len(irot) + 1
	iloc := box("iloc")
	mdat := box("mdat") + 8
	for at := iloc + 12; at+4 <= iloc+u32(iloc); at++ {
		if u32(at) == mdat-shift {
			grow(at, shift)
			return data
		}
	}
	t.Fatal("primary item offset not found")
	return nil
}
