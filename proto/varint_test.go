package proto_test

import (
	"bytes"
	"math"
	"testing"

	"github.com/mcstatus-io/mcutil/v4/proto"
)

func TestVarInt(t *testing.T) {
	tests := []struct {
		value int32
		data  []byte
	}{
		{0, []byte{0x00}},
		{1, []byte{0x01}},
		{127, []byte{0x7F}},
		{128, []byte{0x80, 0x01}},
		{255, []byte{0xFF, 0x01}},
		{256, []byte{0x80, 0x02}},
		{767, []byte{0xFF, 0x05}},
		{769, []byte{0x81, 0x06}},
		{16384, []byte{0x80, 0x80, 0x01}},
		{2097151, []byte{0xFF, 0xFF, 0x7F}},
		{math.MaxInt32, []byte{0xFF, 0xFF, 0xFF, 0xFF, 0x07}},
		{-1, []byte{0xFF, 0xFF, 0xFF, 0xFF, 0x0F}},
		{math.MinInt32, []byte{0x80, 0x80, 0x80, 0x80, 0x08}},
	}

	for _, test := range tests {
		buf := &bytes.Buffer{}

		if err := proto.WriteVarInt(test.value, buf); err != nil {
			t.Fatal(err)
		}

		if !bytes.Equal(buf.Bytes(), test.data) {
			t.Errorf("unexpected data for %d (expected=% X, received=% X)", test.value, test.data, buf.Bytes())
		}

		value, err := proto.ReadVarInt(bytes.NewReader(test.data))

		if err != nil {
			t.Fatal(err)
		}

		if value != test.value {
			t.Errorf("unexpected value for % X (expected=%d, received=%d)", test.data, test.value, value)
		}
	}
}
