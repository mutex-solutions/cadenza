package selfupdate

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	_ "embed"
	"encoding/asn1"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// SignatureName is the release file that signs checksums.txt: a Sigstore
// bundle the release workflow makes with keyless Cosign (RELEASING.md).
const SignatureName = "checksums.txt.sigstore.json"

// FirstSigned is the first release with a signature. Older ones are
// installed on their checksum alone, which only happens when somebody names
// one: every program that holds this check is newer than they are.
const FirstSigned = "0.3.5"

// ErrUnsigned means a release that must be signed has no signature file.
var ErrUnsigned = errors.New("the release has no signature")

// ErrBadSignature means the signature does not prove that the release
// workflow made this checksums.txt.
var ErrBadSignature = errors.New("the signature does not match")

// ErrUnknownSigner means the signature comes from an authority this program
// does not know: Sigstore changed its certificates after it was built.
var ErrUnknownSigner = errors.New("signed in a way this version cannot check")

// Signer says whose signature a release must carry.
type Signer struct {
	// Roots and Intermediates are the authority that gives the release
	// workflow its signing certificate. Without roots nothing passes.
	Roots, Intermediates *x509.CertPool
	// Workflows are the workflows that may sign; the certificate must name
	// one of them at the release's tag. More than one only while the
	// workflow moves.
	Workflows []string
	// Issuer is who vouches for the workflow's name.
	Issuer string
}

//go:embed sigstore.pem
var sigstorePEM []byte

// ReleaseSigner is who signs Cadenza's releases: release.yml of this
// repository, named by GitHub, certified by Sigstore's public authority.
// sigstore.pem holds that authority's root and intermediate; when Sigstore
// announces new ones, add them here some releases before they are used.
func ReleaseSigner() Signer {
	roots, inter := x509.NewCertPool(), x509.NewCertPool()
	for _, c := range pemCerts(sigstorePEM) {
		if bytes.Equal(c.RawSubject, c.RawIssuer) {
			roots.AddCert(c)
		} else {
			inter.AddCert(c)
		}
	}
	return Signer{
		Roots: roots, Intermediates: inter,
		Workflows: []string{"https://github.com/mutex-solutions/cadenza/.github/workflows/release.yml"},
		Issuer:    "https://token.actions.githubusercontent.com",
	}
}

// pemCerts returns the certificates in a PEM file.
func pemCerts(b []byte) []*x509.Certificate {
	var out []*x509.Certificate
	for {
		var block *pem.Block
		if block, b = pem.Decode(b); block == nil {
			return out
		}
		if c, err := x509.ParseCertificate(block.Bytes); err == nil {
			out = append(out, c)
		}
	}
}

// Fulcio's certificate extensions that name the issuer: as plain text (1.1)
// and as an ASN.1 string (1.8).
var (
	oidIssuer   = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, 1}
	oidIssuerV2 = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, 8}
)

// bundle is the part of a Sigstore bundle this check reads.
type bundle struct {
	VerificationMaterial struct {
		Certificate struct {
			RawBytes []byte `json:"rawBytes"`
		} `json:"certificate"`
	} `json:"verificationMaterial"`
	MessageSignature struct {
		Signature []byte `json:"signature"`
	} `json:"messageSignature"`
}

// Verify checks that sig is the release workflow's signature of sums for
// release version: the certificate comes from the known authority, names the
// workflow at that version's tag, and its key signed exactly these bytes.
// The certificate lives ten minutes, so it is checked at the moment it was
// made. The transparency log entry in the bundle is not checked; Cosign does
// that (SECURITY.md).
func (s Signer) Verify(sums, sig []byte, version string) error {
	return s.verify(sha256.Sum256(sums), sig, "@refs/tags/v"+version)
}

func (s Signer) verify(digest [sha256.Size]byte, sig []byte, ref string) error {
	var b bundle
	if err := json.Unmarshal(sig, &b); err != nil {
		return fmt.Errorf("%w: it is not a Sigstore bundle (%w)", ErrBadSignature, err)
	}
	cert, err := x509.ParseCertificate(b.VerificationMaterial.Certificate.RawBytes)
	if err != nil {
		return fmt.Errorf("%w: it holds no readable certificate (%w)", ErrBadSignature, err)
	}
	if s.Roots == nil {
		return fmt.Errorf("%w: no authority is known", ErrUnknownSigner)
	}
	if _, err := cert.Verify(x509.VerifyOptions{
		Roots: s.Roots, Intermediates: s.Intermediates, CurrentTime: cert.NotBefore,
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning},
	}); err != nil {
		if errors.As(err, new(x509.UnknownAuthorityError)) {
			return fmt.Errorf("%w (%w)", ErrUnknownSigner, err)
		}
		return fmt.Errorf("%w: %w", ErrBadSignature, err)
	}
	if err := s.signedBy(cert, ref); err != nil {
		return err
	}
	key, ok := cert.PublicKey.(*ecdsa.PublicKey)
	if !ok || !ecdsa.VerifyASN1(key, digest[:], b.MessageSignature.Signature) {
		return fmt.Errorf("%w: checksums.txt is not the file that was signed", ErrBadSignature)
	}
	return nil
}

// signedBy checks that cert names nothing but one of the workflows at ref,
// vouched for by the issuer.
func (s Signer) signedBy(cert *x509.Certificate, ref string) error {
	if len(cert.URIs) != 1 || len(cert.EmailAddresses)+len(cert.DNSNames)+len(cert.IPAddresses) != 0 {
		return fmt.Errorf("%w: it was not made by a workflow", ErrBadSignature)
	}
	if got := issuerOf(cert); got != s.Issuer {
		return fmt.Errorf("%w: its signer is vouched for by %q, not %q", ErrBadSignature, got, s.Issuer)
	}
	got := cert.URIs[0].String()
	for _, w := range s.Workflows {
		if got == w+ref {
			return nil
		}
	}
	return fmt.Errorf("%w: it was made by %s, not by the release workflow for this version", ErrBadSignature, got)
}

func issuerOf(cert *x509.Certificate) string {
	var v2 string
	for _, e := range cert.Extensions {
		switch {
		case e.Id.Equal(oidIssuer):
			return string(e.Value)
		case e.Id.Equal(oidIssuerV2):
			if rest, err := asn1.Unmarshal(e.Value, &v2); err != nil || len(rest) != 0 {
				v2 = ""
			}
		}
	}
	return v2
}

// SignedChecksums downloads release version's checksums.txt and, from
// FirstSigned on, checks its signature first. The error is ErrNotFound when
// there is no such release, ErrUnsigned, ErrBadSignature or ErrUnknownSigner
// when the signature fails, and anything else when the download failed.
func (s Source) SignedChecksums(ctx context.Context, version string) (map[string]string, error) {
	sums, err := s.Download(ctx, version, "checksums.txt")
	if err != nil {
		return nil, err
	}
	// A pre-release counts as its version: 0.3.5-rc.1 is signed too.
	number, _, _ := strings.Cut(version, "-")
	if spec.ReleaseOlder(number, FirstSigned) {
		return Checksums(sums), nil
	}
	sig, err := s.Download(ctx, version, SignatureName)
	if errors.Is(err, ErrNotFound) {
		return nil, ErrUnsigned
	}
	if err != nil {
		return nil, err
	}
	if err := s.Signer.Verify(sums, sig, strings.TrimPrefix(version, "v")); err != nil {
		return nil, err
	}
	return Checksums(sums), nil
}
