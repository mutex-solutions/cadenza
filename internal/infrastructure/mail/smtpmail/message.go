package smtpmail

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// mailbox keeps the display name out of the SMTP envelope. ParseAddress
// decodes encoded words, so check for newlines after decoding too.
func mailbox(s string) (*mail.Address, error) {
	a, err := mail.ParseAddress(s)
	if err != nil || strings.ContainsAny(s, "\r\n") || strings.ContainsAny(a.Name, "\r\n") {
		return nil, kernel.Invalid("use one email address on one line, like mai@example.com")
	}
	if err := kernel.CheckMailAddress(a.Address); err != nil {
		return nil, err
	}
	return a, nil
}

// mailboxHeader uses net/mail's RFC 2047 encoding for display names.
func mailboxHeader(s string) string {
	a, err := mailbox(s)
	if err != nil {
		return ""
	}
	if a.Name == "" {
		return strings.TrimSuffix(strings.TrimPrefix(a.String(), "<"), ">")
	}
	return a.String()
}

// Address is the bare address in a sender such as "Cadenza <c@example.com>".
func Address(from string) string {
	if a, err := mailbox(from); err == nil {
		return a.Address
	}
	return ""
}

// Message is m as an email ready for SMTP DATA. With an HTML part it is
// multipart/alternative, the text first; without one it stays a plain-text
// email. Line breaks are taken out of header values, so nothing in them can
// add a header.
func Message(from string, m account.Mail, now time.Time) []byte {
	var b bytes.Buffer
	header := func(k, v string) {
		b.WriteString(k + ": " + oneLine(v) + "\r\n")
	}
	header("From", mailboxHeader(from))
	header("To", mailboxHeader(m.To))
	if m.ReplyTo != "" {
		header("Reply-To", mailboxHeader(m.ReplyTo))
	}
	header("Subject", mime.QEncoding.Encode("utf-8", oneLine(m.Subject)))
	header("Date", now.UTC().Format(time.RFC1123Z))
	id := messageID()
	header("Message-ID", "<"+id+"@"+domainOf(Address(from))+">")
	header("MIME-Version", "1.0")
	if m.HTML == "" {
		header("Content-Type", "text/plain; charset=utf-8")
		header("Content-Transfer-Encoding", "quoted-printable")
		b.WriteString("\r\n")
		writePart(&b, m.Text)
		return b.Bytes()
	}
	boundary := "cadenza-" + id
	header("Content-Type", `multipart/alternative; boundary="`+boundary+`"`)
	b.WriteString("\r\n")
	part := func(contentType, body string) {
		b.WriteString("--" + boundary + "\r\n")
		b.WriteString("Content-Type: " + contentType + "\r\n")
		b.WriteString("Content-Transfer-Encoding: quoted-printable\r\n")
		b.WriteString("\r\n")
		writePart(&b, body)
		b.WriteString("\r\n")
	}
	part("text/plain; charset=utf-8", m.Text)
	part("text/html; charset=utf-8", m.HTML)
	b.WriteString("--" + boundary + "--\r\n")
	return b.Bytes()
}

// writePart writes s as one quoted-printable body part with CRLF line ends.
func writePart(b *bytes.Buffer, s string) {
	w := quotedprintable.NewWriter(b)
	// Writing into a bytes.Buffer can't fail.
	_, _ = w.Write([]byte(strings.ReplaceAll(s, "\n", "\r\n")))
	_ = w.Close()
}

func oneLine(s string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(s)
}

func domainOf(addr string) string {
	if i := strings.LastIndexByte(addr, '@'); i >= 0 && i < len(addr)-1 {
		return addr[i+1:]
	}
	return "cadenza.local"
}

func messageID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic("smtpmail: crypto/rand failed: " + err.Error())
	}
	return hex.EncodeToString(b)
}
