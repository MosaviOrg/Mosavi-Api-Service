package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Missing pubkey header -> 4604 (returned before the service; the service is passed as nil).
func TestChannelProxy_MyChannelList_MissingPubkey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := &ChannelProxyController{ChannelProxyService: nil}
	engine := gin.New()
	engine.GET("/api/v1/me/channels", ctrl.MyChannelList)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me/channels", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	var result res.Result[any]
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
	assert.Equal(t, xerror.InvalidRequestHeaderError.Code, result.Code) // 4604
}

// GET /api/v1/search: pubkey present, keyword missing -> 4601 (returned before the service).
func TestChannelProxy_Search_MissingKeyword(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := &ChannelProxyController{ChannelProxyService: nil}
	engine := gin.New()
	engine.GET("/api/v1/search", ctrl.SearchChannels)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/search", nil)
	req.Header.Set("pubkey", "pk")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	var result res.Result[any]
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
	assert.Equal(t, xerror.RequestParamsFormatError.Code, result.Code) // 4601
}

// GET /api/v1/links/preview: pubkey present, linkCode missing -> 4601 (returned before the service).
func TestChannelProxy_LinkPreview_MissingLinkCode(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := &ChannelProxyController{ChannelProxyService: nil}
	engine := gin.New()
	engine.GET("/api/v1/links/preview", ctrl.LinkPreview)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/links/preview", nil)
	req.Header.Set("pubkey", "pk")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	var result res.Result[any]
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
	assert.Equal(t, xerror.RequestParamsFormatError.Code, result.Code) // 4601
}
