// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"bytes"
	"errors"
	"io"
	"unicode/utf8"
)

var malformed = errors.New("invalid Minecraft frame")

func put(v int) []byte {
	var b []byte
	for v >= 128 {
		b = append(b, byte(v)|128)
		v >>= 7
	}
	return append(b, byte(v))
}
func readInt(r io.Reader) (int, error) {
	var b [1]byte
	v := 0
	for i := 0; i < 5; i++ {
		if _, e := io.ReadFull(r, b[:]); e != nil {
			return 0, e
		}
		if i == 4 && b[0] > 15 {
			return 0, malformed
		}
		v |= int(b[0]&127) << (7 * i)
		if b[0] < 128 {
			return v, nil
		}
	}
	return 0, malformed
}
func frame(r io.Reader, limit int) ([]byte, error) {
	n, e := readInt(r)
	if e != nil || n < 1 || n > limit {
		return nil, malformed
	}
	b := make([]byte, n)
	_, e = io.ReadFull(r, b)
	return b, e
}
func handshake(c io.Reader) ([]byte, int, int, error) {
	var raw bytes.Buffer
	p, e := frame(io.TeeReader(c, &raw), 8192)
	if e != nil || p[0] != 0 {
		return nil, 0, 0, malformed
	}
	b := bytes.NewReader(p[1:])
	v, e := readInt(b)
	if e != nil {
		return nil, 0, 0, e
	}
	size, e := readInt(b)
	if e != nil || size > b.Len()-3 {
		return nil, 0, 0, malformed
	}
	b.Seek(int64(size+2), io.SeekCurrent)
	state, e := readInt(b)
	if e != nil || state < 1 || state > 3 || b.Len() != 0 {
		return nil, 0, 0, malformed
	}
	return raw.Bytes(), v, state, nil
}
func send(w io.Writer, b []byte) error {
	_, e := w.Write(append(put(len(b)), b...))
	return e
}

// Only the temporary configuration connection ends here. The real server
// independently authenticates the new connection and enforces its whitelist.
func redirect(c io.ReadWriter, version int, n *edge) error {
	p, e := frame(c, 256)
	if e != nil || p[0] != 0 {
		return malformed
	}
	b := bytes.NewReader(p[1:])
	size, e := readInt(b)
	if e != nil || size < 1 || size > 64 || b.Len() != size+16 {
		return malformed
	}
	name := p[len(p)-16-size : len(p)-16]
	if !utf8.Valid(name) || utf8.RuneCount(name) > 16 {
		return malformed
	}
	success := append([]byte{2}, p[len(p)-16:]...)
	success = append(success, put(size)...)
	success = append(success, name...)
	success = append(success, 0)
	if version <= 767 {
		success = append(success, 0)
	}
	if e = send(c, success); e != nil {
		return e
	}
	ack, e := frame(c, 1)
	if e != nil || ack[0] != 3 {
		return malformed
	}
	out := append([]byte{11}, put(len(n.host))...)
	out = append(out, n.host...)
	out = append(out, put(n.port)...)
	return send(c, out)
}
