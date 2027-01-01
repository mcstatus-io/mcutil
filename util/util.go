package util

import (
	"context"
	"net"
	"strconv"
	"strings"
)

const (
	// DefaultJavaPort is the default port used by Minecraft Java Edition servers.
	DefaultJavaPort = 25565
	// DefaultBedrockPort is the default port used by Minecraft Bedrock Edition servers.
	DefaultBedrockPort = 19132
)

// LookupSRV resolves any Minecraft SRV record from the DNS of the domain.
func LookupSRV(host string) (*net.SRV, error) {
	return LookupSRVContext(context.Background(), host)
}

// LookupSRVContext resolves any Minecraft SRV record from the DNS of the domain, and stops as soon as the
// context is done.
func LookupSRVContext(ctx context.Context, host string) (*net.SRV, error) {
	_, addrs, err := net.DefaultResolver.LookupSRV(ctx, "minecraft", "tcp", host)

	if err != nil {
		return nil, err
	}

	if len(addrs) < 1 {
		return nil, nil
	}

	return addrs[0], nil
}

// ParseAddress parses the host and port out of an address string. This method will return a nil
// port if there is not one specified in the string. An IPv6 address takes its port in brackets
// ("[2001:db8::1]:25565"), and is returned without them.
func ParseAddress(host string) (string, *uint16, error) {
	// An IP address on its own, as the colons of an IPv6 address are not a port's
	if net.ParseIP(host) != nil {
		return host, nil, nil
	}

	// An IPv6 address in brackets, without a port
	if inner, ok := strings.CutPrefix(host, "["); ok {
		if inner, ok = strings.CutSuffix(inner, "]"); ok && net.ParseIP(inner) != nil {
			return inner, nil, nil
		}
	}

	hostname, port, err := net.SplitHostPort(host)

	// Connecting to an empty host would connect to the local machine instead
	if len(host) < 1 || (err == nil && len(hostname) < 1) {
		return "", nil, &net.AddrError{Err: "missing host in address", Addr: host}
	}

	if err != nil {
		if addrError, ok := err.(*net.AddrError); ok && addrError.Err == "missing port in address" {
			return host, nil, nil
		}

		return "", nil, err
	}

	parsedPort, err := strconv.ParseUint(port, 10, 16)

	if err != nil {
		return "", nil, err
	}

	newPort := uint16(parsedPort)

	return hostname, &newPort, nil
}
