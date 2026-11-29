// Copyright (c) The Hayro Authors
//
// Use of this source code is governed by the Apache-2.0 or MIT license that
// can be found in the LICENSE-APACHE and LICENSE-MIT files.

// This file ports hayro-syntax src/crypto/mod.rs, which upstream ported from
// pdf.js.
//
// Port: the modules aes, md5, rc4, sha256, sha384 and sha512 of upstream
// become crypto/aes, crypto/cipher, crypto/md5, crypto/rc4, crypto/sha256 and
// crypto/sha512 (D16). The derivation of the keys and the standard security
// handler stay here.

package syntax

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"crypto/rc4"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"errors"
	"unicode/utf8"

	"github.com/xo/ivy"
)

// passwordPadding is PASSWORD_PADDING in hayro-syntax src/crypto/mod.rs.
var passwordPadding = [32]byte{
	0x28, 0xBF, 0x4E, 0x5E, 0x4E, 0x75, 0x8A, 0x41, 0x64, 0x00, 0x4E, 0x56, 0xFF, 0xFA, 0x01, 0x08,
	0x2E, 0x2E, 0x00, 0xB6, 0xD0, 0x68, 0x3E, 0x80, 0x2F, 0x0C, 0xA9, 0xFE, 0x64, 0x53, 0x69, 0x7A,
}

// DecryptionError is DecryptionError in hayro-syntax src/crypto/mod.rs. It
// is an error of the decryption.
//
// Port: each case wraps a sentinel error of ivy: ivy.ErrPassword for
// PasswordProtected, ivy.ErrUnsupported for UnsupportedAlgorithm, and
// ivy.ErrFormat for InvalidEncryption.
type DecryptionError uint8

// The cases of DecryptionError in hayro-syntax src/crypto/mod.rs.
const (
	// DecryptionPasswordProtected is DecryptionError::PasswordProtected: the
	// password is missing or wrong.
	DecryptionPasswordProtected DecryptionError = iota + 1
	// DecryptionInvalidEncryption is DecryptionError::InvalidEncryption: the
	// encryption is not valid.
	DecryptionInvalidEncryption
	// DecryptionUnsupportedAlgorithm is
	// DecryptionError::UnsupportedAlgorithm: the encryption uses an
	// algorithm that the package does not support.
	DecryptionUnsupportedAlgorithm
)

// Error returns the message of the error.
func (e DecryptionError) Error() string {
	switch e {
	case DecryptionPasswordProtected:
		return "decrypting pdf: " + ivy.ErrPassword.Error()
	case DecryptionUnsupportedAlgorithm:
		return "decrypting pdf: unsupported algorithm: " + ivy.ErrUnsupported.Error()
	}
	return "decrypting pdf: invalid encryption: " + ivy.ErrFormat.Error()
}

// Unwrap returns the sentinel error of ivy for the case.
func (e DecryptionError) Unwrap() error {
	switch e {
	case DecryptionPasswordProtected:
		return ivy.ErrPassword
	case DecryptionUnsupportedAlgorithm:
		return ivy.ErrUnsupported
	}
	return ivy.ErrFormat
}

// decryptor is Decryptor in hayro-syntax src/crypto/mod.rs. It holds the
// key of the file and the cipher of each kind of data.
type decryptor struct {
	key     []byte
	strings cipherKind
	streams cipherKind
	// cryptFilters maps the name of a crypt filter to its cipher. A nil
	// cipher is a filter with an unknown method.
	cryptFilters  map[Name]*cipherKind
	plainMetadata bool
	// metadataID is the identifier of the metadata stream of the catalog,
	// when the file does not encrypt its metadata.
	metadataID    ObjectIdentifier
	hasMetadataID bool
}

// targetKind is the case of a decryptionTarget.
type targetKind uint8

const (
	targetString targetKind = iota
	targetStream
	targetNamed
)

// decryptionTarget is DecryptionTarget in hayro-syntax src/crypto/mod.rs.
type decryptionTarget struct {
	kind targetKind
	name Name
}

// newDecryptor is Decryptor::new in hayro-syntax src/crypto/mod.rs. It
// builds the decryptor of the standard security handler from the
// encryption dictionary. When password is wrong, it tries the empty user
// password, which opens a file that needs no password.
func newDecryptor(dict Dict, id, password []byte) (*decryptor, error) {
	d, err := decryptorWithPassword(dict, id, password)
	if errors.Is(err, DecryptionPasswordProtected) && len(password) > 0 {
		return decryptorWithPassword(dict, id, nil)
	}
	return d, err
}

// setMetadataID is Decryptor::set_metadata_id in hayro-syntax
// src/crypto/mod.rs. It marks the stream id as the metadata stream, which
// stays plain when the file does not encrypt its metadata.
func (d *decryptor) setMetadataID(id ObjectIdentifier) {
	if d.plainMetadata {
		d.metadataID, d.hasMetadataID = id, true
	}
}

// decrypt is Decryptor::decrypt in hayro-syntax src/crypto/mod.rs.
func (d *decryptor) decrypt(id ObjectIdentifier, data []byte, target decryptionTarget) ([]byte, bool) {
	var c cipherKind
	switch {
	case target.kind == targetString:
		c = d.strings
	case target.kind == targetStream && d.hasMetadataID && d.metadataID == id:
		c = cipherIdentity
	case target.kind == targetStream:
		c = d.streams
	case target.name == KeyIdentity:
		c = cipherIdentity
	default:
		named, ok := d.cryptFilters[target.name]
		if !ok || named == nil {
			return nil, false
		}
		c = *named
	}
	switch c {
	case cipherIdentity:
		return bytes.Clone(data), true
	case cipherRc4:
		return rc4Crypt(d.objectKey(id, false), data)
	case cipherAes128:
		key := d.objectKey(id, true)
		if len(key) != 16 || len(data) < 16 {
			return nil, false
		}
		return aesDecryptCBC(key, data[16:], data[:16], true)
	}
	if len(d.key) != 32 || len(data) < 16 {
		return nil, false
	}
	return aesDecryptCBC(d.key, data[16:], data[:16], true)
}

// decryptorWithPassword is Decryptor::with_password in hayro-syntax
// src/crypto/mod.rs.
func decryptorWithPassword(dict Dict, id, password []byte) (*decryptor, error) {
	filter, ok := dict.Get[Name](KeyFilter)
	if !ok {
		return nil, DecryptionInvalidEncryption
	}
	if filter != "Standard" {
		return nil, DecryptionUnsupportedAlgorithm
	}
	version, ok := dict.Get[uint8](KeyV)
	if !ok {
		return nil, DecryptionInvalidEncryption
	}
	revision, ok := dict.Get[uint8](KeyR)
	if !ok {
		return nil, DecryptionInvalidEncryption
	}
	encryptMetadata, ok := dict.Get[bool](KeyEncryptMetadata)
	if !ok {
		encryptMetadata = true
	}
	lengthInBytes := func(def uint16) uint16 {
		length, ok := dict.Get[uint16](KeyLength)
		if !ok {
			length = def
		}
		return length / 8
	}
	var keyLength uint16
	var filters cryptFilters
	switch version {
	case 1:
		keyLength, filters = 5, rc4CryptFilters()
	case 2:
		keyLength, filters = lengthInBytes(40), rc4CryptFilters()
	case 4, 5:
		f, err := cryptFiltersFromDict(dict)
		if err != nil {
			return nil, err
		}
		keyLength, filters = 32, f
		if version == 4 {
			keyLength = lengthInBytes(128)
		}
	default:
		return nil, DecryptionUnsupportedAlgorithm
	}
	ownerString, ok := dict.Get[String](KeyO)
	if !ok {
		return nil, DecryptionInvalidEncryption
	}
	userString, ok := dict.Get[String](KeyU)
	if !ok {
		return nil, DecryptionInvalidEncryption
	}
	raw, ok := dict.Get[int64](KeyP)
	if !ok {
		return nil, DecryptionInvalidEncryption
	}
	var key []byte
	var err error
	if revision <= 4 {
		handler := standardRev234{
			revision:    revision,
			keyLength:   int(keyLength),
			ownerString: ownerString,
			userString:  userString,
			// Upstream casts the value to u32, which keeps the low 32
			// bits.
			permissions:     uint32(raw),
			id:              id,
			encryptMetadata: encryptMetadata,
		}
		key, err = handler.fileKey(password)
	} else {
		key, err = fileKeyRev56(dict, revision, password, ownerString, userString)
	}
	if err != nil {
		return nil, err
	}
	// See pdf.js issue 19484.
	if version == 4 && len(key) < 16 {
		key = append(key, make([]byte, 16-len(key))...)
	}
	return &decryptor{
		key:           key,
		strings:       filters.strings,
		streams:       filters.streams,
		cryptFilters:  filters.named,
		plainMetadata: version >= 4 && !encryptMetadata,
	}, nil
}

// objectKey is Decryptor::object_key in hayro-syntax src/crypto/mod.rs. It
// derives the key of one object.
func (d *decryptor) objectKey(id ObjectIdentifier, isAes bool) []byte {
	input := bytes.Clone(d.key)
	var num [4]byte
	binary.LittleEndian.PutUint32(num[:], id.ObjNumber)
	input = append(input, num[:3]...)
	binary.LittleEndian.PutUint32(num[:], uint32(id.GenNumber))
	input = append(input, num[:2]...)
	if isAes {
		input = append(input, "sAlT"...)
	}
	hash := md5.Sum(input)
	return bytes.Clone(hash[:min(len(d.key)+5, 16)])
}

// cipherKind is Cipher in hayro-syntax src/crypto/mod.rs.
type cipherKind uint8

const (
	cipherIdentity cipherKind = iota
	cipherRc4
	cipherAes128
	cipherAes256
)

// cipherFromCryptFilter is Cipher::from_crypt_filter in hayro-syntax
// src/crypto/mod.rs. It reports false for an unknown method.
func cipherFromCryptFilter(dict Dict) (cipherKind, bool) {
	cfm, ok := dict.Get[Name](KeyCFM)
	if !ok {
		return cipherIdentity, true
	}
	switch cfm {
	case "None":
		return cipherIdentity, true
	case "V2":
		return cipherRc4, true
	case "AESV2":
		return cipherAes128, true
	case "AESV3":
		return cipherAes256, true
	}
	return 0, false
}

// cryptFilters is CryptFilters in hayro-syntax src/crypto/mod.rs.
type cryptFilters struct {
	strings cipherKind
	streams cipherKind
	named   map[Name]*cipherKind
}

// rc4CryptFilters is CryptFilters::rc4 in hayro-syntax src/crypto/mod.rs.
func rc4CryptFilters() cryptFilters {
	return cryptFilters{strings: cipherRc4, streams: cipherRc4, named: map[Name]*cipherKind{}}
}

// cryptFiltersFromDict is CryptFilters::from_dict in hayro-syntax
// src/crypto/mod.rs. A filter named Identity in CF does not count. StmF or
// StrF takes the Identity filter when it is missing or names no filter. It
// fails when it names a filter with an unknown method.
func cryptFiltersFromDict(dict Dict) (cryptFilters, error) {
	named := map[Name]*cipherKind{}
	if filters, ok := dict.Get[Dict](KeyCF); ok {
		for _, name := range filters.Keys() {
			if name == KeyIdentity {
				continue
			}
			filter, ok := filters.Get[Dict](name)
			if !ok {
				continue
			}
			if c, ok := cipherFromCryptFilter(filter); ok {
				named[name] = &c
			} else {
				named[name] = nil
			}
		}
	}
	byDefault := func(key Name) (cipherKind, error) {
		name, ok := dict.Get[Name](key)
		if !ok {
			return cipherIdentity, nil
		}
		c, ok := named[name]
		switch {
		case !ok:
			return cipherIdentity, nil
		case c == nil:
			return 0, DecryptionUnsupportedAlgorithm
		}
		return *c, nil
	}
	strings, err := byDefault(KeyStrF)
	if err != nil {
		return cryptFilters{}, err
	}
	streams, err := byDefault(KeyStmF)
	if err != nil {
		return cryptFilters{}, err
	}
	return cryptFilters{strings: strings, streams: streams, named: named}, nil
}

// standardRev234 is StandardRev234 in hayro-syntax src/crypto/mod.rs. It is
// the standard security handler of the revisions 2, 3 and 4.
type standardRev234 struct {
	revision        uint8
	keyLength       int
	ownerString     []byte
	userString      []byte
	permissions     uint32
	id              []byte
	encryptMetadata bool
}

// fileKey is StandardRev234::file_key in hayro-syntax src/crypto/mod.rs. It
// returns the key of the file, when password is the user password or the
// owner password.
func (h *standardRev234) fileKey(password []byte) ([]byte, error) {
	if h.revision < 2 || h.revision > 4 || h.keyLength < 1 || h.keyLength > 16 {
		return nil, DecryptionInvalidEncryption
	}
	encoded, ok := pdfDocEncode(password)
	if !ok {
		return nil, DecryptionPasswordProtected
	}
	if key := h.userPasswordKey(encoded); h.authenticatesUser(key) {
		return key, nil
	}
	if user, ok := h.userPasswordFromOwnerPassword(encoded); ok {
		if key := h.userPasswordKey(user); h.authenticatesUser(key) {
			return key, nil
		}
	}
	return nil, DecryptionPasswordProtected
}

// userPasswordKey is StandardRev234::user_password_key in hayro-syntax
// src/crypto/mod.rs.
func (h *standardRev234) userPasswordKey(password []byte) []byte {
	padded := padPassword(password)
	input := make([]byte, 0, 32+len(h.ownerString)+4+len(h.id)+4)
	input = append(input, padded[:]...)
	input = append(input, h.ownerString...)
	input = binary.LittleEndian.AppendUint32(input, h.permissions)
	input = append(input, h.id...)
	if h.revision >= 4 && !h.encryptMetadata {
		input = append(input, 0xff, 0xff, 0xff, 0xff)
	}
	hash := md5.Sum(input)
	if h.revision >= 3 {
		for range 50 {
			hash = md5.Sum(hash[:h.keyLength])
		}
	}
	return bytes.Clone(hash[:h.keyLength])
}

// authenticatesUser is StandardRev234::authenticates_user in hayro-syntax
// src/crypto/mod.rs.
func (h *standardRev234) authenticatesUser(key []byte) bool {
	if h.revision == 2 {
		result, ok := rc4Rounds(key, passwordPadding[:], h.rounds(false))
		return ok && bytes.Equal(result, h.userString)
	}
	input := make([]byte, 0, 32+len(h.id))
	input = append(input, passwordPadding[:]...)
	input = append(input, h.id...)
	hash := md5.Sum(input)
	result, ok := rc4Rounds(key, hash[:], h.rounds(false))
	return ok && len(h.userString) >= 16 && bytes.Equal(h.userString[:16], result)
}

// userPasswordFromOwnerPassword is
// StandardRev234::user_password_from_owner_password in hayro-syntax
// src/crypto/mod.rs. It decrypts the user password from the entry O with
// the owner password.
func (h *standardRev234) userPasswordFromOwnerPassword(ownerPassword []byte) ([]byte, bool) {
	padded := padPassword(ownerPassword)
	hash := md5.Sum(padded[:])
	if h.revision >= 3 {
		for range 50 {
			hash = md5.Sum(hash[:])
		}
	}
	keyLength := h.keyLength
	if h.revision == 2 {
		keyLength = 5
	}
	return rc4Rounds(hash[:keyLength], h.ownerString, h.rounds(true))
}

// rounds is StandardRev234::rounds in hayro-syntax src/crypto/mod.rs. It
// returns the values that rc4Rounds XORs into the key, in reverse order when
// reverse is true.
func (h *standardRev234) rounds(reverse bool) []byte {
	if h.revision == 2 {
		return []byte{0}
	}
	out := make([]byte, 20)
	for i := range out {
		out[i] = byte(i)
		if reverse {
			out[i] = byte(19 - i)
		}
	}
	return out
}

// fileKeyRev56 is file_key_rev56 in hayro-syntax src/crypto/mod.rs. It
// returns the key of the file of the revisions 5 and 6.
func fileKeyRev56(dict Dict, revision uint8, password, ownerString, userString []byte) ([]byte, error) {
	password = password[:min(len(password), 127)]
	if len(ownerString) < 48 || len(userString) < 48 {
		return nil, DecryptionInvalidEncryption
	}
	ownerString, userString = ownerString[:48], userString[:48]
	var keySalt, userKey []byte
	var encryptedKey Name
	h, err := hashRev56(password, ownerString[32:40], userString, revision)
	if err != nil {
		return nil, err
	}
	if bytes.Equal(h[:], ownerString[:32]) {
		keySalt, userKey, encryptedKey = ownerString[40:], userString, KeyOE
	} else {
		h, err := hashRev56(password, userString[32:40], nil, revision)
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(h[:], userString[:32]) {
			return nil, DecryptionPasswordProtected
		}
		keySalt, userKey, encryptedKey = userString[40:], nil, KeyUE
	}
	intermediateKey, err := hashRev56(password, keySalt, userKey, revision)
	if err != nil {
		return nil, err
	}
	encrypted, ok := dict.Get[String](encryptedKey)
	if !ok || len(encrypted) != 32 {
		return nil, DecryptionInvalidEncryption
	}
	out, ok := aesDecryptCBC(intermediateKey[:], encrypted, make([]byte, 16), false)
	if !ok {
		return nil, DecryptionInvalidEncryption
	}
	return out, nil
}

// hashRev56 is hash_rev56 in hayro-syntax src/crypto/mod.rs. It is the hash
// of the revisions 5 and 6.
func hashRev56(password, salt, userKey []byte, revision uint8) ([32]byte, error) {
	input := make([]byte, 0, len(password)+len(salt)+len(userKey))
	input = append(input, password...)
	input = append(input, salt...)
	input = append(input, userKey...)
	hash := sha256.Sum256(input)
	if revision == 5 {
		return hash, nil
	}
	k := hash[:]
	var round uint16
	for {
		single := make([]byte, 0, len(password)+len(k)+len(userKey))
		single = append(single, password...)
		single = append(single, k...)
		single = append(single, userKey...)
		k1 := bytes.Repeat(single, 64)
		block, err := aes.NewCipher(k[:16])
		if err != nil {
			return [32]byte{}, DecryptionInvalidEncryption
		}
		// The length of k1 is a multiple of 64, so the padding of upstream
		// falls away when it truncates the result.
		e := make([]byte, len(k1))
		cipher.NewCBCEncrypter(block, k[16:32]).CryptBlocks(e, k1)
		// The first 16 bytes as a big endian number modulo 3. Since 256 is
		// 1 modulo 3, it is the sum of the bytes modulo 3.
		var sum uint
		for _, b := range e[:16] {
			sum += uint(b)
		}
		switch sum % 3 {
		case 0:
			h := sha256.Sum256(e)
			k = h[:]
		case 1:
			h := sha512.Sum384(e)
			k = h[:]
		default:
			h := sha512.Sum512(e)
			k = h[:]
		}
		round++
		if round >= 64 && uint16(e[len(e)-1]) <= round-32 {
			break
		}
	}
	var result [32]byte
	copy(result[:], k[:32])
	return result, nil
}

// rc4Rounds is rc4_rounds in hayro-syntax src/crypto/mod.rs. It runs RC4
// over data once for each round, with the key XORed with the round.
func rc4Rounds(key, data, rounds []byte) ([]byte, bool) {
	out := bytes.Clone(data)
	k := make([]byte, len(key))
	for _, round := range rounds {
		for i, b := range key {
			k[i] = b ^ round
		}
		var ok bool
		if out, ok = rc4Crypt(k, out); !ok {
			return nil, false
		}
	}
	return out, true
}

// padPassword is pad_password in hayro-syntax src/crypto/mod.rs.
func padPassword(password []byte) [32]byte {
	var padded [32]byte
	n := copy(padded[:], password)
	copy(padded[n:], passwordPadding[:32-n])
	return padded
}

// pdfDocEncode is pdf_doc_encode in hayro-syntax src/crypto/mod.rs. It
// encodes a password of UTF-8 in PDFDocEncoding. It reports false when the
// password is not valid UTF-8, or when it holds a character that
// PDFDocEncoding does not have.
func pdfDocEncode(password []byte) ([]byte, bool) {
	if !utf8.Valid(password) {
		return nil, false
	}
	out := make([]byte, 0, len(password))
	for _, c := range string(password) {
		b, ok := pdfDocByte(c)
		if !ok {
			return nil, false
		}
		out = append(out, b)
	}
	return out, true
}

// The characters of PDFDocEncoding from the bytes 0x18 and 0x80, as
// pdf_doc_byte in hayro-syntax src/crypto/mod.rs lists them.
var (
	pdfDocAt0x18 = [8]rune{'\u02D8', '\u02C7', '\u02C6', '\u02D9', '\u02DD', '\u02DB', '\u02DA', '\u02DC'}
	pdfDocAt0x80 = [31]rune{
		'\u2022', '\u2020', '\u2021', '\u2026', '\u2014', '\u2013', '\u0192',
		'\u2044', '\u2039', '\u203A', '\u2212', '\u2030', '\u201E', '\u201C',
		'\u201D', '\u2018', '\u2019', '\u201A', '\u2122', '\uFB01', '\uFB02',
		'\u0141', '\u0152', '\u0160', '\u0178', '\u017D', '\u0131', '\u0142',
		'\u0153', '\u0161', '\u017E',
	}
)

// pdfDocByte is pdf_doc_byte in hayro-syntax src/crypto/mod.rs. It returns
// the byte of the character c in PDFDocEncoding.
func pdfDocByte(c rune) (byte, bool) {
	switch {
	case c == '\t' || c == '\n' || c == '\r' || (c >= ' ' && c <= '~') ||
		(c >= 0xA1 && c <= 0xAC) || (c >= 0xAE && c <= 0xFF):
		return byte(c), true
	case c == '\u20AC':
		return 0xA0, true
	}
	for i, r := range pdfDocAt0x18 {
		if r == c {
			return 0x18 + byte(i), true
		}
	}
	for i, r := range pdfDocAt0x80 {
		if r == c {
			return 0x80 + byte(i), true
		}
	}
	return 0, false
}

// aesDecryptCBC is AESCipher::decrypt_cbc in hayro-syntax
// src/crypto/aes.rs, on crypto/aes. It decrypts the whole blocks of data,
// and it drops a valid padding when unpad is true. The size of the key
// selects AES-128 or AES-256.
func aesDecryptCBC(key, data, iv []byte, unpad bool) ([]byte, bool) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, false
	}
	n := len(data) - len(data)%aes.BlockSize
	result := make([]byte, n)
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(result, data[:n])
	if unpad && len(result) > 0 {
		padLen := int(result[len(result)-1])
		if padLen > 0 && padLen <= 16 && len(result) >= padLen {
			start := len(result) - padLen
			if bytes.Count(result[start:], []byte{byte(padLen)}) == padLen {
				result = result[:start]
			}
		}
	}
	return result, true
}

// rc4Crypt is Rc4::decrypt in hayro-syntax src/crypto/rc4.rs, on
// crypto/rc4. It fails for a key that crypto/rc4 refuses, where upstream
// panics for an empty key.
func rc4Crypt(key, data []byte) ([]byte, bool) {
	c, err := rc4.NewCipher(key)
	if err != nil {
		return nil, false
	}
	out := make([]byte, len(data))
	c.XORKeyStream(out, data)
	return out, true
}
