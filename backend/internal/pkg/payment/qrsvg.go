package payment

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"strconv"

	qrcode "github.com/skip2/go-qrcode"
)

// RenderQRSVGDataURL encodes payload into a full ISO/IEC 18004 (Versions 1..40, zero truncation)
// QR Code SVG data URI powered by github.com/skip2/go-qrcode.
func RenderQRSVGDataURL(payload string) string {
	svg := RenderQRSVG(payload)
	if svg == "" {
		return ""
	}
	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))
}

func RenderQRSVG(payload string) string {
	if payload == "" {
		return ""
	}
	qr, err := qrcode.New(payload, qrcode.Medium)
	if err != nil {
		// Fall back to Level Low for ultra-long payloads up to 2,953 UTF-8 bytes
		qr, err = qrcode.New(payload, qrcode.Low)
		if err != nil || qr == nil {
			return ""
		}
	}
	bitmap := qr.Bitmap()
	total := len(bitmap)
	if total == 0 {
		return ""
	}

	var b bytes.Buffer
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 `)
	b.WriteString(strconv.Itoa(total))
	b.WriteByte(' ')
	b.WriteString(strconv.Itoa(total))
	b.WriteString(`" shape-rendering="crispEdges"><rect width="100%" height="100%" fill="#ffffff"/><path fill="#111111" d="`)
	for y := 0; y < total; y++ {
		row := bitmap[y]
		for x := 0; x < len(row); x++ {
			if row[x] {
				fmt.Fprintf(&b, "M%d,%dh1v1h-1z", x, y)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String()
}
