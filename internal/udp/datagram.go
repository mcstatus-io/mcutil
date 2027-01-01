// Package udp contains the networking that is shared by every protocol that uses UDP.
package udp

import (
	"bytes"
	"io"
	"math"
)

// maxDatagramSize is the largest size that a datagram can have. Anything that does not fit into the buffer that a
// datagram is read into is lost, so reading into a smaller one would cut large responses short.
const maxDatagramSize = math.MaxUint16

// ReadDatagram reads a single datagram, up to the limit in bytes.
func ReadDatagram(r io.Reader, limitBytes int64) (*bytes.Reader, error) {
	data := make([]byte, max(min(limitBytes, maxDatagramSize), 0))

	n, err := r.Read(data)

	if err != nil {
		return nil, err
	}

	return bytes.NewReader(data[:n]), nil
}
