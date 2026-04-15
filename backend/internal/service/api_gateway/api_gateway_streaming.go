package apigatewaysvc

import (
	"io"
	"net/http"
)

const maxCapturedResponseBytes = 1 << 20

type limitedBuffer struct {
	data  []byte
	limit int
}

func newLimitedBuffer(limit int) *limitedBuffer {
	if limit <= 0 {
		limit = maxCapturedResponseBytes
	}
	return &limitedBuffer{
		data:  make([]byte, 0, limit),
		limit: limit,
	}
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if remaining := b.limit - len(b.data); remaining > 0 {
		if len(p) > remaining {
			b.data = append(b.data, p[:remaining]...)
		} else {
			b.data = append(b.data, p...)
		}
	}
	return len(p), nil
}

func (b *limitedBuffer) Bytes() []byte {
	return append([]byte(nil), b.data...)
}

func streamResponseBody(writer http.ResponseWriter, body io.Reader, captureLimit int) ([]byte, error) {
	capture := newLimitedBuffer(captureLimit)
	buffer := make([]byte, 32*1024)
	flusher, canFlush := writer.(http.Flusher)

	for {
		readSize, readErr := body.Read(buffer)
		if readSize > 0 {
			chunk := buffer[:readSize]
			_, _ = capture.Write(chunk)
			if _, err := writer.Write(chunk); err != nil {
				return capture.Bytes(), err
			}
			if canFlush {
				flusher.Flush()
			}
		}

		if readErr != nil {
			if readErr == io.EOF {
				return capture.Bytes(), nil
			}
			return capture.Bytes(), readErr
		}
	}
}
