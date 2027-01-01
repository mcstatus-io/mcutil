package status_test

import (
	"bytes"
	"encoding/binary"
	"unicode/utf16"
)

// legacyPacket returns the kick packet that a server responds with to a legacy ping.
func legacyPacket(status string) []byte {
	data := utf16.Encode([]rune(status))

	packet := &bytes.Buffer{}
	packet.WriteByte(0xFF)
	binary.Write(packet, binary.BigEndian, uint16(len(data)))
	binary.Write(packet, binary.BigEndian, data)

	return packet.Bytes()
}
