package hostclient

import (
	"context"
	"net/http"
	"net/url"

	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

var _ sharing.LinkRemote = (*Client)(nil)

// Readers asks the host who accepted a copy by its link.
func (c *Client) Readers(ctx context.Context, conn sharing.Conn, id, after string) (sharing.CopyReaders, error) {
	path := pathCopies + "/" + url.PathEscape(id) + "/status"
	if after != "" {
		path += "?after=" + url.QueryEscape(after)
	}
	var out sharing.CopyReaders
	err := c.call(ctx, conn, http.MethodGet, path, nil, &out)
	return out, err
}

// TakeOut has the host take a copy by link from one person there.
func (c *Client) TakeOut(ctx context.Context, conn sharing.Conn, id, person string) error {
	return c.call(ctx, conn, http.MethodPost, pathCopies+"/"+url.PathEscape(id)+"/recipients/"+url.PathEscape(person)+"/remove", struct{}{}, nil)
}
