package service

import (
	"fmt"
	"strings"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/channel"
)

// ChannelProxyService is the thin proxy to the channel service:
// calls the channel service internal API (/internal/v1/me/channels, links/preview, search, search/channels) and passes data through raw; transport failures map to the Mosavi-Api-Service upstream error code.
// The business logic (aggregation / state / search / name filling) is entirely on the channel side and is not repeated in this layer.
type ChannelProxyService struct {
	client *channel.Client
}

func NewChannelProxyService(client *channel.Client) *ChannelProxyService {
	return &ChannelProxyService{client: client}
}

// MyChannelList -> channel GET /internal/v1/me/channels.
func (s *ChannelProxyService) MyChannelList(ctx *apicontext.ApiContext, pubkey, since, page, pageSize string) (*channel.Envelope, error) {
	return s.wrap(ctx, "my_channels", func() (*channel.Envelope, error) {
		return s.client.MyChannelList(ctx, pubkey, since, page, pageSize)
	})
}

// LinkPreview -> routed by prefix: ch_ -> channel GET /internal/v1/links/preview; gr_ -> not supported yet (reserved); others -> invalid prefix (the channel is not called).
func (s *ChannelProxyService) LinkPreview(ctx *apicontext.ApiContext, linkCode string) (*channel.Envelope, error) {
	switch {
	case strings.HasPrefix(linkCode, "ch_"):
		return s.wrap(ctx, "link_preview", func() (*channel.Envelope, error) {
			return s.client.PreviewByLinkCode(ctx, linkCode)
		})
	case strings.HasPrefix(linkCode, "gr_"):
		return nil, xerror.GroupPreviewUnsupported // groups are not implemented, branch reserved
	default:
		return nil, xerror.LinkCodePrefixInvalid
	}
}

// SearchChannels -> channel GET /internal/v1/search (first screen).
func (s *ChannelProxyService) SearchChannels(ctx *apicontext.ApiContext, pubkey, keyword, page, pageSize string) (*channel.Envelope, error) {
	return s.wrap(ctx, "search", func() (*channel.Envelope, error) {
		return s.client.SearchChannels(ctx, pubkey, keyword, page, pageSize)
	})
}

// SearchUnjoinedChannels -> channel GET /internal/v1/search/channels (continued loading).
func (s *ChannelProxyService) SearchUnjoinedChannels(ctx *apicontext.ApiContext, pubkey, keyword, scope, page, pageSize string) (*channel.Envelope, error) {
	return s.wrap(ctx, "search_channels", func() (*channel.Envelope, error) {
		return s.client.SearchUnjoinedChannels(ctx, pubkey, keyword, scope, page, pageSize)
	})
}

// wrap unifies the transport error mapping: client error (not configured / unreachable / non-200 / parse failure) -> ChannelUpstreamError;
// on success it returns the upstream Envelope (including business code/msg/data, passed through by the controller).
func (s *ChannelProxyService) wrap(ctx *apicontext.ApiContext, tag string, fn func() (*channel.Envelope, error)) (*channel.Envelope, error) {
	env, err := fn()
	if err != nil {
		// logged once by the controller (passthrough), with the trace ids
		return nil, xerror.WithCause(xerror.ChannelUpstreamError, fmt.Errorf("[CHANNEL_PROXY][%s][UPSTREAM]: %w", tag, err))
	}
	return env, nil
}
