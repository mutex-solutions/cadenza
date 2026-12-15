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

	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// Address is the bare address in a sender such as "Cadenza <c@example.com>".
func Address(from string) string {
	if a, err := mail.ParseAddress(from); err == nil {
		return a.Address
	}
	return strings.TrimSpace(from)
}

// Message is m as a plain-text email, ready for SMTP DATA. Line breaks are
// taken out of header values, so nothing in them can add a header.
func Message(from string, m account.Mail, now time.Time) []byte {
	var b bytes.Buffer
	header := func(k, v string) {
		b.WriteString(k + ": " + oneLine(v) + "\r\n")
	}
	header("From", from)
	header("To", m.To)
	header("Subject", mime.QEncoding.Encode("utf-8", oneLine(m.Subject)))
	header("Date", now.UTC().Format(time.RFC1123Z))
	header("Message-ID", "<"+messageID()+"@"+domainOf(Address(from))+">")
	header("MIME-Version", "1.0")
	header("Content-Type", "text/plain; charset=utf-8")
	header("Content-Transfer-Encoding", "quoted-printable")
	b.WriteString("\r\n")
	w := quotedprintable.NewWriter(&b)
	// Writing into a bytes.Buffer can't fail.
	_, _ = w.Write([]byte(strings.ReplaceAll(m.Text, "\n", "\r\n")))
	_ = w.Close()
	return b.Bytes()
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
