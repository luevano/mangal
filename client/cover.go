package client

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/provider/loader"
)

// maxCover is the largest cover taken, as libmangal's downloads.
const maxCover = 20 << 20

// Cover is the image at the url (a metadata cover), as a download gets it.
func Cover(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("get cover: %w", err)
	}
	req.Header.Set("User-Agent", config.Download.UserAgent.Get())
	resp, err := loader.ProviderHTTPClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("get cover: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("get cover: GET %s: %s", url, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxCover+1))
	switch {
	case err != nil:
		return nil, fmt.Errorf("get cover: %w", err)
	case len(data) > maxCover:
		return nil, fmt.Errorf("get cover: GET %s: bigger than %d MB", url, maxCover>>20)
	case !strings.HasPrefix(http.DetectContentType(data), "image/"):
		return nil, fmt.Errorf("get cover: GET %s: not an image", url)
	}
	return data, nil
}
