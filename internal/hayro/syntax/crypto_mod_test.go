// Copyright (c) The Hayro Authors
//
// Use of this source code is governed by the Apache-2.0 or MIT license that
// can be found in the LICENSE-APACHE and LICENSE-MIT files.

// This file tests the decryption with the encrypted files of hayro
// tests/manifest_custom.json, and it ports the tests encrypted_unknown_cfm
// and encrypted_no_metadata_encryption of hayro tests/tests/load.rs.

package syntax

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/xo/ivy"
)

// readCryptoFile reads a file of testdata/crypto.
func readCryptoFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "crypto", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// isPlainContent reports whether a content stream holds only printable
// ASCII and white space, as the content of the test files does once it is
// decrypted.
func isPlainContent(data []byte) bool {
	for _, b := range data {
		if (b < ' ' || b > '~') && b != '\n' && b != '\r' && b != '\t' {
			return false
		}
	}
	return len(data) > 0
}

func TestDecryption(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		file     string
		password string
	}{
		{"encrypted_aes_128.pdf", ""},
		{"encrypted_aes_256.pdf", ""},
		{"encrypted_aes_256_hardened.pdf", ""},
		{"encrypted_rc4_rev2.pdf", ""},
		{"encrypted_rc4_rev3.pdf", ""},
		{"encrypted_crypt_filter_streams.pdf", ""},
		{"encrypted_no_stmf.pdf", ""},
		{"encrypted_no_strf.pdf", ""},
		{"encrypted_cf_identity_ignored.pdf", ""},
		{"encrypted_no_metadata_encryption.pdf", ""},
		// The owner password opens the file at the revisions 2 to 4.
		{"owner_password_rc4_40.pdf", "owner"},
		{"owner_password_rc4_128.pdf", "owner"},
		{"owner_password_aes_128.pdf", "owner"},
		// A wrong password falls back to the empty user password.
		{"password_wrong_empty_user.pdf", "wrong"},
		// The password is encoded in PDFDocEncoding.
		{"password_pdfdoc_encoding.pdf", "\u00E9t\u00E9\u20AC"},
	} {
		t.Run(tt.file, func(t *testing.T) {
			t.Parallel()
			pdf, err := NewPdfWithPassword(readCryptoFile(t, tt.file), tt.password)
			if err != nil {
				t.Fatal(err)
			}
			pages := pdf.Pages().Slice()
			if len(pages) == 0 {
				t.Fatal("no pages")
			}
			data, ok := pages[0].PageStream()
			if !ok || !isPlainContent(data) {
				t.Errorf("content %q, %v", data, ok)
			}
		})
	}
}

func TestDecryptionPasswords(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		file     string
		password string
	}{
		{"owner_password_rc4_40.pdf", ""},
		{"owner_password_rc4_128.pdf", "wrong"},
		{"owner_password_aes_128.pdf", "OWNER"},
		{"password_pdfdoc_encoding.pdf", ""},
		// The password is not valid UTF-8.
		{"password_pdfdoc_encoding.pdf", "\xe9t\xe9\x80"},
	} {
		if _, err := NewPdfWithPassword(readCryptoFile(t, tt.file), tt.password); !errors.Is(err, ivy.ErrPassword) {
			t.Errorf("%s, %q: got %v, want ivy.ErrPassword", tt.file, tt.password, err)
		}
	}
}

// TestEncryptedUnknownCFM is encrypted_unknown_cfm in hayro
// tests/tests/load.rs.
func TestEncryptedUnknownCFM(t *testing.T) {
	t.Parallel()
	_, err := NewPdf(readCryptoFile(t, "encrypted_unknown_cfm.pdf"))
	var lerr *LoadPdfError
	if !errors.As(err, &lerr) || lerr.Decryption != DecryptionUnsupportedAlgorithm || !errors.Is(err, ivy.ErrUnsupported) {
		t.Fatalf("got %v", err)
	}
}

// TestEncryptedNoMetadataEncryption is encrypted_no_metadata_encryption in
// hayro tests/tests/load.rs.
func TestEncryptedNoMetadataEncryption(t *testing.T) {
	t.Parallel()
	pdf, err := NewPdf(readCryptoFile(t, "encrypted_no_metadata_encryption.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	stream, ok := pdf.XRef().Get[Stream](NewObjectIdentifier(6, 0))
	if !ok {
		t.Fatal("no stream 6")
	}
	data, err := stream.DecodedData()
	if err != nil || !bytes.HasPrefix(data, []byte("<?xpacket begin=")) {
		t.Fatalf("got %q, %v", data, err)
	}
}

func TestPdfDocEncode(t *testing.T) {
	t.Parallel()
	got, ok := pdfDocEncode([]byte("\u00E9t\u00E9\u20AC\u2022\u02D8\t"))
	if want := []byte{0xe9, 't', 0xe9, 0xa0, 0x80, 0x18, '\t'}; !ok || !bytes.Equal(got, want) {
		t.Errorf("got %x, %v, want %x", got, ok, want)
	}
	for _, s := range []string{"\u00AD", "\u0100", "\x00", "\xff"} {
		if _, ok := pdfDocEncode([]byte(s)); ok {
			t.Errorf("%q: encoded", s)
		}
	}
}
