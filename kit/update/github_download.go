package update

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

func (g *GitHubSource) Download(ctx context.Context, assetURL string, limit int64) ([]byte, error) {
	if limit <= 0 {
		limit = maxArchiveSize
	}
	if err := g.secure(assetURL); err != nil {
		return nil, fmt.Errorf("download release asset: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	request, err := g.request(ctx, assetURL)
	if err != nil {
		return nil, fmt.Errorf("download release asset: %w", err)
	}
	request.Header.Set("Accept", "application/octet-stream")
	response, err := g.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("download release asset: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download release asset: %w", statusError(response))
	}
	data, err := readIdle(response.Body, limit+1, g.idleTimeout, cancel)
	if err != nil {
		return nil, fmt.Errorf("download release asset: %w", err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("release asset exceeds %d bytes", limit)
	}
	return data, nil
}

func readIdle(body io.Reader, limit int64, idle time.Duration, cancel context.CancelFunc) ([]byte, error) {
	timer := time.AfterFunc(idle, cancel)
	defer timer.Stop()
	var data []byte
	buffer := make([]byte, 64<<10)
	for int64(len(data)) < limit {
		count, err := body.Read(buffer[:min(int64(len(buffer)), limit-int64(len(data)))])
		data = append(data, buffer[:count]...)
		timer.Reset(idle)
		if err == io.EOF {
			return data, nil
		}
		if err != nil {
			return nil, err
		}
	}
	return data, nil
}
