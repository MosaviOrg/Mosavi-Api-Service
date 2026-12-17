package service

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/config"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/channel"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestApiCtx() *apicontext.ApiContext {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	return apicontext.NewApiContext(c)
}

func newProxyWithBaseURL(url string) *ChannelProxyService {
	return NewChannelProxyService(channel.NewClient(config.Env{ChannelService: config.ChannelService{BaseUrl: url}}))
}

// prefix routing: gr_ -> not supported yet; not ch_/gr_ -> invalid prefix; neither calls the channel.
func TestChannelProxyLinkPreview_PrefixRouting(t *testing.T) {
	svc := newProxyWithBaseURL("") // empty base: if the client were called by mistake it would yield ChannelUpstreamError, making it easy to tell apart the prefix short-circuit
	ctx := newTestApiCtx()

	_, err := svc.LinkPreview(ctx, "gr_abc")
	assert.Equal(t, xerror.GroupPreviewUnsupported, err)

	_, err = svc.LinkPreview(ctx, "xx_abc")
	assert.Equal(t, xerror.LinkCodePrefixInvalid, err)

	_, err = svc.LinkPreview(ctx, "plainnoprefix")
	assert.Equal(t, xerror.LinkCodePrefixInvalid, err)
}

// Transport failure (base not configured) -> ChannelUpstreamError (wrap mapping, the proxy's own error).
func TestChannelProxy_UpstreamUnavailable(t *testing.T) {
	svc := newProxyWithBaseURL("")
	ctx := newTestApiCtx()

	_, err := svc.MyChannelList(ctx, "pk", "", "", "")
	assert.ErrorIs(t, err, xerror.ChannelUpstreamError)

	// The ch_ prefix really calls the client (not configured) -> ChannelUpstreamError
	_, err = svc.LinkPreview(ctx, "ch_abc")
	assert.ErrorIs(t, err, xerror.ChannelUpstreamError)
}

// Successful pass-through: the channel service returns code=0 + data, and the service returns the Envelope as is (raw data).
func TestChannelProxy_PassthroughSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/internal/v1/me/channels", r.URL.Path)
		assert.Equal(t, "pk1", r.URL.Query().Get("pubkey"))
		assert.Equal(t, "100", r.URL.Query().Get("since"))
		// S-1: outbound carries trace headers, linking the traceIds on both sides
		assert.NotEmpty(t, r.Header.Get("Trace-Id"))
		assert.NotEmpty(t, r.Header.Get("Root-Trace-Id"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"msg":"success","data":{"page":1,"pageSize":20,"hasMore":false}}`))
	}))
	defer srv.Close()

	svc := newProxyWithBaseURL(srv.URL)
	env, err := svc.MyChannelList(newTestApiCtx(), "pk1", "100", "", "")
	require.NoError(t, err)
	assert.Equal(t, 0, env.Code)
	assert.JSONEq(t, `{"page":1,"pageSize":20,"hasMore":false}`, string(env.Data))
}

// Error pass-through: the channel service returns HTTP 200 + a business code (7604), the service does not map it and returns it as is (passed through by the controller).
// Also verifies that the link preview does not forward pubkey to the channel service.
func TestChannelProxy_PassthroughUpstreamBusinessCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/internal/v1/links/preview", r.URL.Path)
		assert.Empty(t, r.URL.Query().Get("pubkey")) // pubkey is not forwarded
		assert.Equal(t, "ch_x", r.URL.Query().Get("linkCode"))
		_, _ = w.Write([]byte(`{"code":7604,"msg":"invite link has expired","data":null}`))
	}))
	defer srv.Close()

	svc := newProxyWithBaseURL(srv.URL)
	env, err := svc.LinkPreview(newTestApiCtx(), "ch_x")
	require.NoError(t, err) // transport succeeds, the business code is passed through from upstream
	assert.Equal(t, 7604, env.Code)
}
