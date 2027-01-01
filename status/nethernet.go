package status

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/mcstatus-io/mcutil/v4/formatting"
	"github.com/mcstatus-io/mcutil/v4/internal/dialer"
	"github.com/mcstatus-io/mcutil/v4/options"
	"github.com/mcstatus-io/mcutil/v4/response"
)

var (
	defaultNetherNetStatusOptions = options.StatusNetherNet{
		Timeout:           time.Second * 5,
		ReceiveLimitBytes: 1 << 20, // 1 Megabyte
	}
)

type rawNetherNetStatus struct {
	Name       string  `json:"name"`
	Protocol   *int64  `json:"protocol"`
	Version    *string `json:"version"`
	Level      string  `json:"level"`
	Players    *int64  `json:"players"`
	MaxPlayers *int64  `json:"maxPlayers"`
	GameType   *int64  `json:"gameType"`
}

// NetherNet retrieves the status of a Bedrock Edition Minecraft server over HTTP or HTTPS signaling.
func NetherNet(ctx context.Context, hostname string, port uint16, options ...options.StatusNetherNet) (*response.StatusNetherNet, error) {
	opts := parseNetherNetStatusOptions(options...)
	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)

	defer cancel()

	address := net.JoinHostPort(hostname, strconv.Itoa(int(port)))
	schemes := [...]string{"https", "http"}
	client := &http.Client{
		Transport: &http.Transport{
			DialContext:       dialer.New(opts.Dialer, opts.Timeout).DialContext,
			DisableKeepAlives: true,
			ForceAttemptHTTP2: true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	r := make(chan *response.StatusNetherNet, len(schemes))
	e := make(chan error, len(schemes))

	for _, scheme := range schemes {
		go func() {
			defer recoverToError(e)

			result, err := getStatusNetherNet(ctx, client, address, scheme, opts.ReceiveLimitBytes)

			if err != nil {
				e <- fmt.Errorf("statusnethernet: %s probe: %w", scheme, err)
			} else {
				r <- result
			}
		}()
	}

	var errs []error

	for range schemes {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case result := <-r:
			return result, nil
		case err := <-e:
			errs = append(errs, err)
		}
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return nil, errors.Join(errs...)
}

func parseNetherNetStatusOptions(opts ...options.StatusNetherNet) options.StatusNetherNet {
	if len(opts) < 1 {
		return defaultNetherNetStatusOptions
	}

	result := opts[0]
	result.Timeout = cmp.Or(result.Timeout, defaultNetherNetStatusOptions.Timeout)
	result.ReceiveLimitBytes = cmp.Or(result.ReceiveLimitBytes, defaultNetherNetStatusOptions.ReceiveLimitBytes)

	return result
}

// https://mojang.github.io/bedrock-protocol-docs/guides/nether-net-onboarding-guide/#capability-check-and-server-info
func getStatusNetherNet(ctx context.Context, client *http.Client, address, scheme string, receiveLimitBytes int64) (*response.StatusNetherNet, error) {
	endpoint := url.URL{
		Scheme: scheme,
		Host:   address,
		Path:   "/v1/join",
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)

	if err != nil {
		return nil, err
	}

	req.Header.Set("Accept", "application/json")

	receiveStart := time.Now()
	resp, err := client.Do(req)

	if err != nil {
		return nil, err
	}

	defer resp.Body.Close()

	latency := time.Since(receiveStart)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("received unexpected HTTP status (%s)", resp.Status)
	}

	// Read one extra byte to detect responses that exceed the limit.
	data, err := io.ReadAll(io.LimitReader(resp.Body, min(receiveLimitBytes, math.MaxInt64-1)+1))

	if err != nil {
		return nil, err
	}

	if int64(len(data)) > receiveLimitBytes {
		return nil, fmt.Errorf("response exceeds receive limit (%d bytes)", receiveLimitBytes)
	}

	var rawResponse *rawNetherNetStatus

	if err := json.Unmarshal(data, &rawResponse); err != nil {
		return nil, err
	}

	if rawResponse == nil {
		return nil, errors.New("expected a JSON object")
	}

	if *rawResponse == (rawNetherNetStatus{}) {
		return nil, errors.New("response contains no status fields")
	}

	return formatNetherNetStatusResponse(rawResponse, latency)
}

func formatNetherNetStatusResponse(rawResponse *rawNetherNetStatus, latency time.Duration) (*response.StatusNetherNet, error) {
	result := &response.StatusNetherNet{
		ProtocolVersion: rawResponse.Protocol,
		Version:         rawResponse.Version,
		OnlinePlayers:   rawResponse.Players,
		MaxPlayers:      rawResponse.MaxPlayers,
		GamemodeID:      rawResponse.GameType,
		Latency:         latency,
	}

	var motd string

	if strings.TrimSpace(rawResponse.Name) != "" {
		motd = rawResponse.Name
	}

	if strings.TrimSpace(rawResponse.Level) != "" {
		motd += "\n" + rawResponse.Level
	}

	if motd != "" {
		parsedMOTD, err := formatting.ParseBedrock(motd)

		if err != nil {
			return nil, err
		}

		result.MOTD = parsedMOTD
	}

	if rawResponse.GameType != nil {
		switch *rawResponse.GameType {
		case 0:
			result.Gamemode = new("Survival")
		case 1:
			result.Gamemode = new("Creative")
		case 2:
			result.Gamemode = new("Adventure")
		}
	}

	return result, nil
}
