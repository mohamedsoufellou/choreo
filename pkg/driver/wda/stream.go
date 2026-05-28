package wda

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

const mjpegBoundary = "--BoundaryString"

// OpenMJPEGStream connects to WDA's MJPEG TCP broadcaster and returns a channel of JPEG frames.
func OpenMJPEGStream(ctx context.Context, port uint16) (<-chan []byte, error) {
	dialer := net.Dialer{Timeout: 5 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return nil, fmt.Errorf("mjpeg dial: %w", err)
	}

	ch := make(chan []byte, 1)

	go func() {
		defer conn.Close()
		defer close(ch)

		// WDA starts broadcasting only after the client sends any data.
		_, _ = conn.Write([]byte{0})

		reader := bufio.NewReader(conn)
		if err := readHTTPHeaders(reader); err != nil {
			return
		}

		for {
			select {
			case <-ctx.Done():
				return
			default:
			}

			jpeg, err := readMjpegPart(reader)
			if err != nil {
				return
			}
			if len(jpeg) == 0 {
				continue
			}

			select {
			case ch <- jpeg:
			case <-ctx.Done():
				return
			default:
				select {
				case <-ch:
				default:
				}
				select {
				case ch <- jpeg:
				case <-ctx.Done():
					return
				default:
				}
			}
		}
	}()

	return ch, nil
}

func readHTTPHeaders(r *bufio.Reader) error {
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return err
		}
		if line == "\r\n" || strings.TrimSpace(line) == "" {
			return nil
		}
	}
}

func readMjpegPart(r *bufio.Reader) ([]byte, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, mjpegBoundary) {
		return nil, fmt.Errorf("unexpected mjpeg boundary: %q", line)
	}

	contentLength := 0
	for {
		hdr, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		if hdr == "\r\n" {
			break
		}
		hdr = strings.TrimSpace(hdr)
		if strings.HasPrefix(strings.ToLower(hdr), "content-length:") {
			parts := strings.SplitN(hdr, ":", 2)
			if len(parts) == 2 {
				contentLength, _ = strconv.Atoi(strings.TrimSpace(parts[1]))
			}
		}
	}

	if contentLength <= 0 {
		return nil, fmt.Errorf("invalid mjpeg content length: %d", contentLength)
	}

	data := make([]byte, contentLength)
	if _, err := io.ReadFull(r, data); err != nil {
		return nil, err
	}

	// Trailing CRLF after JPEG payload (sometimes doubled).
	for {
		b, err := r.Peek(2)
		if err != nil || len(b) < 2 {
			break
		}
		if b[0] == '\r' && b[1] == '\n' {
			_, _ = r.ReadByte()
			_, _ = r.ReadByte()
			continue
		}
		break
	}

	return data, nil
}
