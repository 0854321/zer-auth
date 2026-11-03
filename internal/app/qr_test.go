package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

func TestDecodeProvisioningQR(t *testing.T) {
	uri := "otpauth://totp/GitHub:zer@example.com?secret=JBSWY3DPEHPK3PXP&issuer=GitHub"
	matrix, err := qrcode.NewQRCodeWriter().Encode(uri, gozxing.BarcodeFormat_QR_CODE, 320, 320, nil)
	if err != nil {
		t.Fatal(err)
	}
	im := image.NewGray(image.Rect(0, 0, matrix.GetWidth(), matrix.GetHeight()))
	for y := 0; y < matrix.GetHeight(); y++ {
		for x := 0; x < matrix.GetWidth(); x++ {
			c := color.Gray{Y: 255}
			if matrix.Get(x, y) {
				c.Y = 0
			}
			im.SetGray(x, y, c)
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, im); err != nil {
		t.Fatal(err)
	}
	text, err := decodeQR(data.Bytes())
	if err != nil || text != uri {
		t.Fatalf("QR decode failed: %q, %v", text, err)
	}
	if _, err := decodeQR([]byte("not an image")); err == nil {
		t.Fatal("invalid image accepted")
	}
}
