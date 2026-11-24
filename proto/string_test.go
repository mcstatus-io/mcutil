package proto_test

import (
	"bytes"
	"errors"
	"io"
	"testing"

	"github.com/mcstatus-io/mcutil/v4/proto"
)

func TestReadString(t *testing.T) {
	buf := &bytes.Buffer{}

	if err := proto.WriteString("hello", buf); err != nil {
		t.Fatal(err)
	}

	data, err := proto.ReadString(buf)

	if err != nil {
		t.Fatal(err)
	}

	if string(data) != "hello" {
		t.Fatalf("unexpected string (expected=%q, received=%q)", "hello", data)
	}
}

func TestReadStringNegativeLength(t *testing.T) {
	// Varint -1 followed by some data
	_, err := proto.ReadString(bytes.NewReader([]byte{0xFF, 0xFF, 0xFF, 0xFF, 0x0F, 'a'}))

	if !errors.Is(err, proto.ErrNegativeStringLength) {
		t.Fatalf("unexpected error (expected=%v, received=%v)", proto.ErrNegativeStringLength, err)
	}
}

func TestReadStringTruncated(t *testing.T) {
	// Varint 2147483647 followed by far less data than the length claims
	_, err := proto.ReadString(bytes.NewReader([]byte{0xFF, 0xFF, 0xFF, 0xFF, 0x07, 'a', 'b', 'c'}))

	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("unexpected error (expected=%v, received=%v)", io.ErrUnexpectedEOF, err)
	}
}
