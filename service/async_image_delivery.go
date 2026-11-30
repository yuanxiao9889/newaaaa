package service

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/QuantumNous/new-api/model"
	"github.com/google/uuid"
	"golang.org/x/sync/singleflight"
)

type imageDownloadHTTPStatus int

func (s imageDownloadHTTPStatus) Error() string {
	return fmt.Sprintf("download image failed with status %d", int(s))
}

// Only defer delivery of an actual provider result URL on transport failures.
// Invalid image data, unsafe destinations and permanent HTTP rejections retain
// their existing failure semantics. Each subsequent GET rechecks fetch policy.
func canDeferImageDownload(source string, err error) bool {
	u, parseErr := url.Parse(source)
	if parseErr != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	var status imageDownloadHTTPStatus
	if errors.As(err, &status) {
		return status == http.StatusTooManyRequests || (status >= 500 && status < 600)
	}
	var dnsErr *net.DNSError
	var opErr *net.OpError
	return errors.As(err, &dnsErr) || errors.As(err, &opErr) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, os.ErrDeadlineExceeded)
}

var deferredImageDownloads singleflight.Group

// MaterializeDeferredImage is reached after the content route has verified the
// caller and expiry. Concurrent readers share a download, never a generation.
func MaterializeDeferredImage(task *model.Task, asset model.AsyncImageAsset) error {
	if !asset.DeferredDownload || asset.SourceURL == "" || asset.LocalPath == "" || time.Now().Unix() >= task.PrivateData.ExpiresAt {
		return errors.New("image result unavailable")
	}
	_, err, _ := deferredImageDownloads.Do(asset.LocalPath, func() (any, error) {
		if _, err := os.Stat(asset.LocalPath); !os.IsNotExist(err) {
			return nil, err
		}
		channel, err := model.GetChannelById(task.ChannelId, false)
		if err != nil {
			return nil, err
		}
		staged := &model.Task{TaskID: uuid.NewString()}
		if err := StoreAsyncImageResult(staged, channel.GetSetting().Proxy, asset.SourceURL); err != nil {
			return nil, err
		}
		defer os.Remove(staged.PrivateData.LocalPath)
		if err := os.Rename(staged.PrivateData.LocalPath, asset.LocalPath); err != nil {
			return nil, err
		}
		if time.Now().Unix() >= task.PrivateData.ExpiresAt {
			_ = os.Remove(asset.LocalPath)
			return nil, errors.New("image result expired")
		}
		return nil, nil
	})
	return err
}
