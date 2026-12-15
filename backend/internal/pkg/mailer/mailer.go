// Package mailer provides pure Go stdlib Electronic Invoice PDF 1.4 generation
// and SMTP/TLS multipart email delivery (implicit TLS 465 + STARTTLS 587).
package mailer

import (
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"github.com/halocanvas/halo-canvas/backend/internal/pkg/config"
)

type InvoicePDFInput struct {
	InvoiceID  string
	OrderNo    string
	TitleType  string
	TitleName  string
	TaxNo      string
	AmountYuan string
	Email      string
	IssuedAt   time.Time
}

// BuildElectronicInvoicePDF generates a standards-compliant PDF 1.4 billing invoice document.
func BuildElectronicInvoicePDF(in InvoicePDFInput) []byte {
	issuedTime := in.IssuedAt
	if issuedTime.IsZero() {
		issuedTime = time.Now()
	}
	titleAscii := sanitizePDFAscii(in.TitleName, "HaloCanvas Customer")
	taxNo := sanitizePDFAscii(in.TaxNo, "N/A")
	titleType := "Personal"
	if in.TitleType == "company" {
		titleType = "Enterprise"
	}

	lines := []string{
		"HaloCanvas Electronic Billing Invoice / Receipt",
		"------------------------------------------------------------",
		"Invoice No:   " + sanitizePDFAscii(in.InvoiceID, "INV-0001"),
		"Order No:     " + sanitizePDFAscii(in.OrderNo, "HC-0001"),
		"Issue Date:   " + issuedTime.In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04:05") + " (UTC+8)",
		"Title Type:   " + titleType,
		"Payer Title:  " + titleAscii,
		"Taxpayer ID:  " + taxNo,
		"Recipient:    " + sanitizePDFAscii(in.Email, ""),
		"------------------------------------------------------------",
		"Service Item: HaloCanvas AI Multimodal Compute & Software License",
		"Currency:     CNY (RMB)",
		"Total Paid:   CNY " + sanitizePDFAscii(in.AmountYuan, "0.00"),
		"Status:       PAID & ISSUED",
		"------------------------------------------------------------",
		"Issued digitally by HaloCanvas Commercial Billing Engine.",
	}

	var stream bytes.Buffer
	stream.WriteString("BT\n/F1 12 Tf\n54 740 Td\n18 TL\n")
	for i, line := range lines {
		if i == 0 {
			fmt.Fprintf(&stream, "(%s) Tj\nT*\n/F1 10 Tf\n", escapePDFString(line))
		} else {
			fmt.Fprintf(&stream, "(%s) Tj\nT*\n", escapePDFString(line))
		}
	}
	stream.WriteString("ET\n")
	contentBytes := stream.Bytes()

	objects := []string{
		"1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n",
		"2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n",
		"3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>\nendobj\n",
		"4 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Courier >>\nendobj\n",
		fmt.Sprintf("5 0 obj\n<< /Length %d >>\nstream\n%sendstream\nendobj\n", len(contentBytes), string(contentBytes)),
	}

	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects)+1)
	for i, obj := range objects {
		offsets[i+1] = pdf.Len()
		pdf.WriteString(obj)
	}
	xrefStart := pdf.Len()
	fmt.Fprintf(&pdf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for i := 1; i <= len(objects); i++ {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xrefStart)
	return pdf.Bytes()
}

func sanitizePDFAscii(raw, fallback string) string {
	var b strings.Builder
	for _, r := range raw {
		if r >= 32 && r <= 126 {
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		if strings.TrimSpace(raw) != "" {
			// Include hex UTF-8 summary when title contains non-ASCII CJK characters
			return fmt.Sprintf("%s [UTF8:%x]", fallback, []byte(strings.TrimSpace(raw)))
		}
		return fallback
	}
	return out
}

func escapePDFString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `(`, `\(`, `)`, `\)`)
	return r.Replace(s)
}

type Sender struct {
	cfg config.SMTPConfig
}

func NewSender(cfg config.SMTPConfig) *Sender {
	return &Sender{cfg: cfg}
}

func (s *Sender) Enabled() bool {
	return s != nil && s.cfg.Configured()
}

func (s *Sender) SendInvoiceEmail(toEmail, orderNo, amountYuan, downloadURL string, pdfBytes []byte) error {
	if !s.Enabled() {
		return errors.New("SMTP is not configured")
	}
	recipient := strings.TrimSpace(toEmail)
	if recipient == "" || !strings.Contains(recipient, "@") {
		return errors.New("invalid recipient email")
	}
	boundary := "HaloInvoiceBoundary20261214"
	subject := "【哈喽画布】电子发票已开具（订单 " + orderNo + "）"
	encodedSubj := "=?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(subject)) + "?="

	var msg bytes.Buffer
	fmt.Fprintf(&msg, "From: %s\r\n", s.cfg.From)
	fmt.Fprintf(&msg, "To: %s\r\n", recipient)
	fmt.Fprintf(&msg, "Subject: %s\r\n", encodedSubj)
	msg.WriteString("MIME-Version: 1.0\r\n")
	fmt.Fprintf(&msg, "Content-Type: multipart/mixed; boundary=%q\r\n\r\n", boundary)

	// Part 1: HTML body
	fmt.Fprintf(&msg, "--%s\r\n", boundary)
	msg.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
	msg.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
	htmlBody := fmt.Sprintf(
		`<div style="font-family:sans-serif;line-height:1.7;color:#1c1917;"><h3>您好，您的哈喽画布电子发票已开具</h3><p>订单编号：<b>%s</b><br/>开票金额：<b>¥%s</b></p><p>电子发票 PDF 已随本邮件附件发送，您也可以点击链接下载：<a href="%s">%s</a></p></div>`,
		orderNo, amountYuan, downloadURL, downloadURL,
	)
	msg.WriteString(wrapBase64Lines(base64.StdEncoding.EncodeToString([]byte(htmlBody))))
	msg.WriteString("\r\n")

	// Part 2: PDF attachment
	if len(pdfBytes) > 0 {
		fileName := "HaloCanvas_Invoice_" + orderNo + ".pdf"
		fmt.Fprintf(&msg, "--%s\r\n", boundary)
		fmt.Fprintf(&msg, "Content-Type: application/pdf; name=%q\r\n", fileName)
		fmt.Fprintf(&msg, "Content-Disposition: attachment; filename=%q\r\n", fileName)
		msg.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
		msg.WriteString(wrapBase64Lines(base64.StdEncoding.EncodeToString(pdfBytes)))
		msg.WriteString("\r\n")
	}
	fmt.Fprintf(&msg, "--%s--\r\n", boundary)

	addr := net.JoinHostPort(s.cfg.Host, strconv.Itoa(s.cfg.Port))
	dialer := &net.Dialer{Timeout: 10 * time.Second}

	if s.cfg.Port == 465 {
		tlsConn, err := tls.DialWithDialer(dialer, "tcp", addr, &tls.Config{
			ServerName: s.cfg.Host,
			MinVersion: tls.VersionTLS12,
		})
		if err != nil {
			return err
		}
		client, err := smtp.NewClient(tlsConn, s.cfg.Host)
		if err != nil {
			_ = tlsConn.Close()
			return err
		}
		defer client.Close()
		if s.cfg.User != "" && s.cfg.Password != "" {
			if err := client.Auth(smtp.PlainAuth("", s.cfg.User, s.cfg.Password, s.cfg.Host)); err != nil {
				return err
			}
		}
		if err := client.Mail(extractEmailAddr(s.cfg.From)); err != nil {
			return err
		}
		if err := client.Rcpt(recipient); err != nil {
			return err
		}
		wc, err := client.Data()
		if err != nil {
			return err
		}
		if _, err := wc.Write(msg.Bytes()); err != nil {
			_ = wc.Close()
			return err
		}
		if err := wc.Close(); err != nil {
			return err
		}
		return client.Quit()
	}

	conn, err := dialer.Dial("tcp", addr)
	if err != nil {
		return err
	}
	client, err := smtp.NewClient(conn, s.cfg.Host)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer client.Close()
	if ok, _ := client.Extension("STARTTLS"); ok {
		_ = client.StartTLS(&tls.Config{ServerName: s.cfg.Host, MinVersion: tls.VersionTLS12})
	}
	if s.cfg.User != "" && s.cfg.Password != "" {
		if ok, _ := client.Extension("AUTH"); ok {
			if err := client.Auth(smtp.PlainAuth("", s.cfg.User, s.cfg.Password, s.cfg.Host)); err != nil {
				return err
			}
		}
	}
	if err := client.Mail(extractEmailAddr(s.cfg.From)); err != nil {
		return err
	}
	if err := client.Rcpt(recipient); err != nil {
		return err
	}
	wc, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := wc.Write(msg.Bytes()); err != nil {
		_ = wc.Close()
		return err
	}
	if err := wc.Close(); err != nil {
		return err
	}
	return client.Quit()
}

func extractEmailAddr(from string) string {
	trimmed := strings.TrimSpace(from)
	if lt := strings.IndexByte(trimmed, '<'); lt >= 0 {
		if gt := strings.IndexByte(trimmed[lt:], '>'); gt > 1 {
			return strings.TrimSpace(trimmed[lt+1 : lt+gt])
		}
	}
	return trimmed
}

func wrapBase64Lines(b64 string) string {
	var out strings.Builder
	for len(b64) > 76 {
		out.WriteString(b64[:76])
		out.WriteString("\r\n")
		b64 = b64[76:]
	}
	if len(b64) > 0 {
		out.WriteString(b64)
	}
	return out.String()
}
