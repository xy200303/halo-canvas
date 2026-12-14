package mailer

import (
	"bufio"
	"bytes"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/config"
)

func TestBuildElectronicInvoicePDFAndSMTPDelivery(t *testing.T) {
	pdf := BuildElectronicInvoicePDF(InvoicePDFInput{
		InvoiceID:  "inv_20261214_01",
		OrderNo:    "HC202612149988",
		TitleType:  "company",
		TitleName:  "上海哈喽智能科技有限公司",
		TaxNo:      "91310000MA1FL8888X",
		AmountYuan: "499.00",
		Email:      "finance@example.com",
		IssuedAt:   time.Date(2026, 12, 14, 4, 0, 0, 0, time.UTC),
	})
	if !bytes.HasPrefix(pdf, []byte("%PDF-1.4\n")) || !bytes.Contains(pdf, []byte("HC202612149988")) || !bytes.HasSuffix(pdf, []byte("%%EOF\n")) {
		t.Fatalf("invalid generated PDF structure (len=%d)", len(pdf))
	}

	// Spin up local SMTP server to verify multipart email + PDF attachment delivery
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("smtp listen: %v", err)
	}
	defer ln.Close()

	receivedCh := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = conn.Write([]byte("220 localhost ESMTP\r\n"))
		r := bufio.NewReader(conn)
		var dataBuf strings.Builder
		inData := false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			if inData {
				if strings.TrimRight(line, "\r\n") == "." {
					inData = false
					_, _ = conn.Write([]byte("250 OK\r\n"))
					receivedCh <- dataBuf.String()
					continue
				}
				dataBuf.WriteString(line)
				continue
			}
			upper := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
				_, _ = conn.Write([]byte("250-localhost\r\n250 OK\r\n"))
			case strings.HasPrefix(upper, "MAIL FROM:"), strings.HasPrefix(upper, "RCPT TO:"):
				_, _ = conn.Write([]byte("250 OK\r\n"))
			case upper == "DATA":
				inData = true
				_, _ = conn.Write([]byte("354 End data with <CR><LF>.<CR><LF>\r\n"))
			case upper == "QUIT":
				_, _ = conn.Write([]byte("221 Bye\r\n"))
				return
			default:
				_, _ = conn.Write([]byte("250 OK\r\n"))
			}
		}
	}()

	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)
	sender := NewSender(config.SMTPConfig{
		Host: host,
		Port: port,
		From: "HaloCanvas Billing <billing@halocanvas.com>",
	})
	if err := sender.SendInvoiceEmail(
		"finance@example.com",
		"HC202612149988",
		"499.00",
		"https://api.halocanvas.com/api/v1/files/f_inv_01",
		pdf,
	); err != nil {
		t.Fatalf("SendInvoiceEmail failed: %v", err)
	}

	rawMail := <-receivedCh
	if !strings.Contains(rawMail, "application/pdf") || !strings.Contains(rawMail, "HaloCanvas_Invoice_HC202612149988.pdf") {
		t.Fatalf("expected attached PDF in SMTP DATA, got:\n%s", rawMail)
	}
}
