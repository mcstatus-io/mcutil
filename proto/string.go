package proto

import (
	"bytes"
	"errors"
	"io"
)

var (
	// ErrNegativeStringLength means the length prefix of a string received from the server is negative.
	ErrNegativeStringLength = errors.New("string: string length is negative")
)

// ReadString reads a varint-prefixed string from the binary reader.
func ReadString(r io.Reader) ([]byte, error) {
	length, err := ReadVarInt(r)

	if err != nil {
		return nil, err
	}

	if length < 0 {
		return nil, ErrNegativeStringLength
	}

	// The buffer grows as data arrives instead of allocating the full length up front, so a large
	// length prefix cannot allocate more memory than the server actually sends.
	data := &bytes.Buffer{}

	if _, err := io.CopyN(data, r, int64(length)); err != nil {
		if err == io.EOF {
			return nil, io.ErrUnexpectedEOF
		}

		return nil, err
	}

	return data.Bytes(), nil
}

// WriteString writes a varint-prefixed string to the binary writer.
func WriteString(val string, w io.Writer) error {
	if err := WriteVarInt(int32(len(val)), w); err != nil {
		return err
	}

	_, err := w.Write([]byte(val))

	return err
}
