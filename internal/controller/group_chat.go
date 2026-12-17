package controller

import (
	"strconv"
	"strings"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/logmask"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/service"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/constant"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/util/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
)

type GroupChatController struct {
	fx.In

	GetGroupBotInfoService *service.GetGroupBotInfoService
	GetUserGroupIDsService *service.GetUserGroupIDsService
	GetGroupMembersService *service.GetGroupMembersService
	GetSessionKeysService  *service.GetSessionKeysService
	AdminKeyService        *service.AdminKeyService
	QRCodeJoinGroupService *service.QRCodeJoinGroupService
	Route                  *gin.RouterGroup `name:"api-group-v1"`
}

// RegisterGroupChatController registers the GroupChatController routes
func RegisterGroupChatController(c GroupChatController) {
	c.Route.GET("/bot", c.GetBotPublicKey)
	c.Route.GET("/user-groups", c.GetUserGroupIDs)
	c.Route.GET("/members", c.GetGroupMembers)
	c.Route.GET("/user_groups", c.GetUserGroups)
	c.Route.GET("/keys", c.GetSessionKeys)
	c.Route.GET("/admin-keys", c.GetAdminKeys)
	c.Route.GET("/keys/all", c.GetSessionKeys)
	c.Route.GET("/admin-keys/all", c.GetAdminKeys)
	c.Route.GET("/join", c.JoinGroupByQRCode)
	c.Route.POST("/leave", c.LeaveGroup)
	c.Route.GET("/gen-pubkey", c.GetGenPubkey)
}

// GetBotPublicKey godoc
// @Summary Retrieve bot public key
// @Description Get the bot's public key
// @Tags group
// @Produce json
// @Success 200 {object} res.Result[string] "Bot's public key"
// @Failure 4701 {object} xerror.Error "Bot public key not found"
// @Router /api/v1/group/bot [get]
func (c *GroupChatController) GetBotPublicKey(ctx *gin.Context) {
	apiCtx := apicontext.NewApiContext(ctx)

	botPubkey, resultCode, err := c.GetGroupBotInfoService.GetGroupBotInfo(apiCtx)
	if err != nil {
		response.LogError(log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId()), err, "[GET_BOT_PUBKEY] failed")
		response.Error(ctx, err)
		return
	}
	response.Success(ctx, botPubkey, resultCode, "getBotPublicKeySuccess")
}

// GetUserGroupIDs godoc
// @Summary Retrieve user's group IDs
// @Description Get the list of group IDs associated with a user based on their public key
// @Tags group
// @Produce json
// @Param pubkey header string true "Public Key"
// @Success 200 {object} res.Result[res.GetUserGroupsResponse] "User's group IDs"
// @Failure 4702 {object} xerror.Error "No groups found for the user"
// @Failure 4604 {object} xerror.Error "Pubkey is required in headers"
// @Router /api/v1/group/user-groups [get]
func (c *GroupChatController) GetUserGroupIDs(ctx *gin.Context) {
	pubkey := ctx.GetHeader("Pubkey")
	if pubkey == "" {
		response.Error(ctx, xerror.InvalidRequestHeaderError)
		return
	}

	apiCtx := apicontext.NewApiContext(ctx)
	groupIDs, resultCode, err := c.GetUserGroupIDsService.GetUserGroupIDs(apiCtx, pubkey)
	if err != nil {
		response.LogError(log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId()), err, "[GET_USER_GROUP_IDS] failed, pubkey=%s", logmask.Pubkey(pubkey))
		response.Error(ctx, err)
		return
	}

	resData := res.GetUserGroupsResponse{
		GroupIDs: groupIDs,
	}

	response.Success(ctx, resData, resultCode, "getUserGroupIDsSuccess")
}

// GetUserGroups godoc
// @Summary Retrieve user's group IDs
// @Description Get the list of group IDs associated with a user based on their public key
// @Tags group
// @Produce json
// @Description Only the caller's own groups can be queried (the pubkey query parameter must equal the verified Pubkey header), except for trusted backend services.
// @Param Pubkey header string true "Caller Public Key (verified by gateway)"
// @Param pubkey query string true "Public Key"
// @Success 200 {object} res.Result[res.GetUserGroupsResponse] "User's group IDs"
// @Failure 4702 {object} xerror.Error "No groups found for the user"
// @Failure 4604 {object} xerror.Error "Pubkey is required in headers"
// @Failure 4709 {object} xerror.Error "Caller is not allowed to query this pubkey"
// @Router /api/v1/group/user_groups [get]
func (c *GroupChatController) GetUserGroups(ctx *gin.Context) {
	pubkey := ctx.Query("pubkey")
	if pubkey == "" {
		response.Error(ctx, xerror.InvalidRequestHeaderError)
		return
	}
	caller := ctx.GetHeader("Pubkey")

	apiCtx := apicontext.NewApiContext(ctx)
	groupIDs, resultCode, err := c.GetUserGroupIDsService.GetUserGroupIDsForCaller(apiCtx, pubkey, caller)
	if err != nil {
		response.LogError(log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId()), err, "[GET_USER_GROUPS] failed, pubkey=%s caller=%s", logmask.Pubkey(pubkey), logmask.Pubkey(caller))
		response.Error(ctx, err)
		return
	}

	resData := res.GetUserGroupsResponse{
		GroupIDs: groupIDs,
	}

	response.Success(ctx, resData, resultCode, "getUserGroupIDsSuccess")
}

// GetGroupMembers godoc
// @Summary Retrieve group members
// @Description Get the list of group members for a group
// @Tags group
// @Produce json
// @Description The caller (verified Pubkey header) must be a current member of the group, except for trusted backend services.
// @Param Pubkey header string true "Caller Public Key (verified by gateway)"
// @Param group_id query string true "Group ID"
// @Success 200 {object} res.Result[res.GetGroupMembersResponse] "Group members"
// @Failure 4704 {object} xerror.Error "Failed to query group members"
// @Failure 4605 {object} xerror.Error "Group ID is required"
// @Failure 4709 {object} xerror.Error "Caller is not a member of the group"
// @Router /api/v1/group/members [get]
func (c *GroupChatController) GetGroupMembers(ctx *gin.Context) {
	groupID := ctx.Query("group_id")
	if groupID == "" {
		response.Error(ctx, xerror.InvalidGroupIDError)
		return
	}
	caller := ctx.GetHeader("Pubkey")

	apiCtx := apicontext.NewApiContext(ctx)
	groupMembers, resultCode, err := c.GetGroupMembersService.GetGroupMembersForCaller(apiCtx, groupID, caller)
	if err != nil {
		response.LogError(log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId()), err, "[GET_GROUP_MEMBERS] failed, groupID=%s caller=%s", groupID, logmask.Pubkey(caller))
		response.Error(ctx, err)
		return
	}

	resData := res.GetGroupMembersResponse{
		GroupMembers: groupMembers,
	}

	response.Success(ctx, resData, resultCode, "getGroupMembersSuccess")
}

// GetSessionKeys godoc
// @Summary Retrieve session keys
// @Description Get the list of session keys for a user.
// @Description - If 'group_id' is provided, returns session keys for that group.
// @Description - If 'group_id' is not provided, returns session keys for all groups the user belongs to.
// @Tags session
// @Produce json
// @Param pubkey header string true "Public Key"
// @Param group_id query string false "Group ID"
// @Success 200 {object} res.Result[res.GetSessionKeysResponse] "Session keys for a group"
// @Success 200 {object} res.Result[res.GetSessionKeysAllResponse] "Session keys for all groups"
// @Failure 4703 {object} xerror.Error "Failed to query session keys"
// @Router /api/v1/keys [get]
func (c *GroupChatController) GetSessionKeys(ctx *gin.Context) {
	pubkey := ctx.GetHeader("Pubkey")
	if pubkey == "" {
		response.Error(ctx, xerror.InvalidRequestHeaderError)
		return
	}

	groupID := ctx.Query("group_id")

	apiCtx := apicontext.NewApiContext(ctx)

	var resData interface{}
	var resultCode int
	var err error

	if groupID != "" {
		resData, resultCode, err = c.GetSessionKeysService.GetSessionKeysByGroup(apiCtx, groupID, pubkey)
	} else {
		resData, resultCode, err = c.GetSessionKeysService.GetSessionKeysAll(apiCtx, pubkey)
	}

	if err != nil {
		response.LogError(log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId()), err,
			"[GET_SESSION_KEYS] failed, pubkey=%s groupID=%s", logmask.Pubkey(pubkey), groupID)
		response.Error(ctx, err)
		return
	}

	response.Success(ctx, resData, resultCode, "getSessionKeysSuccess")
}

// GetAdminKeys godoc
// @Summary Retrieve admin private keys
// @Description Get the list of encrypted admin private keys for a group
// @Tags admin
// @Produce json
// @Param pubkey header string true "Admin Public Key"
// @Param group_id query string true "Group ID"
// @Success 200 {object} res.Result[res.GetAdminKeysResponse] "Admin private keys"
// @Failure 4705 {object} xerror.Error "Failed to query admin private keys"
// @Failure 4706 {object} xerror.Error "No admin private keys found"
// @Router /api/v1/group/admin-keys [get]
func (c *GroupChatController) GetAdminKeys(ctx *gin.Context) {
	apiCtx := apicontext.NewApiContext(ctx)
	logger := log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId())

	adminPubkey := ctx.GetHeader("Pubkey")
	if adminPubkey == "" {
		logger.Debug("[GET_ADMIN_KEYS][MISSING_PUBKEY_HEADER]")
		response.Error(ctx, xerror.InvalidRequestHeaderError)
		return
	}

	groupID := ctx.Query("group_id")
	logger.Debugf("[GET_ADMIN_KEYS][REQUEST] adminPubkey=%s groupID=%s", logmask.Pubkey(adminPubkey), groupID)

	var resData interface{}
	var resultCode int
	var err error

	if groupID != "" {
		resData, resultCode, err = c.AdminKeyService.GetAdminKeys(apiCtx, groupID, adminPubkey)
	} else {
		resData, resultCode, err = c.AdminKeyService.GetAdminKeysAll(apiCtx, adminPubkey)
	}

	if err != nil {
		response.LogError(logger, err, "[GET_ADMIN_KEYS][ERROR] adminPubkey=%s groupID=%s", logmask.Pubkey(adminPubkey), groupID)
		response.Error(ctx, err)
		return
	}

	logger.Debugf("[GET_ADMIN_KEYS][SUCCESS] adminPubkey=%s groupID=%s resultCode=%d", logmask.Pubkey(adminPubkey), groupID, resultCode)
	response.Success(ctx, resData, resultCode, "getAdminKeysSuccess")
}

// JoinGroupByQRCode godoc
// @Summary Join group by QR code
// @Description Allows a new member to join a group by scanning a QR code.
// @Tags group
// @Produce json
// @Param group_id query string true "Group ID"
// @Param created_at query string true "QR code creation time"
// @Param shared_pubkey query string true "Public key of the sharing member"
// @Param sig query string true "Signature of group ID and creation time"
// @Param Pubkey header string true "Public key of the new member (verified by gateway)"
// @Param pubkey query string false "Public key of the new member (legacy; must equal the Pubkey header when present)"
// @Success 200 {object} res.Result[res.GetSessionKeysResponse] "Session keys for the group"
// @Failure 11 {object} xerror.Error "Group requires approval for new members"
// @Failure 12 {object} xerror.Error "An unknown error occurred while joining the group"
// @Failure 16 {object} xerror.Error "Too many group join attempts"
// @Router /api/v1/group/join [get]
func (c *GroupChatController) JoinGroupByQRCode(ctx *gin.Context) {
	groupID := ctx.Query("groupId")
	createdAtStr := ctx.Query("createdAt")
	sharedPubkey := ctx.Query("sharedPubkey")
	sig := ctx.Query("sig")
	// The new member is the Pubkey header the gateway verified. The pubkey query parameter is not covered by the signature
	// (the gateway leaves it out when it computes the signature), but old clients still send it: when present it must equal
	// the Pubkey header, otherwise the request is rejected (joining on behalf of someone else is not allowed).
	pubkey := strings.TrimSpace(ctx.GetHeader("Pubkey"))
	queryPubkey := strings.TrimSpace(ctx.Query("pubkey"))

	if groupID == "" || createdAtStr == "" || sharedPubkey == "" || sig == "" {
		response.Error(ctx, xerror.RequestParamsFormatError)
		return
	}
	if pubkey == "" || len(pubkey) != constant.NostrPubkeyHexLength {
		response.Error(ctx, xerror.InvalidRequestHeaderError)
		return
	}
	if queryPubkey != "" && !strings.EqualFold(queryPubkey, pubkey) {
		response.LogError(requestLogger(ctx), xerror.JoinGroupPubkeyMismatchError,
			"group join rejected: pubkey query parameter does not match the Pubkey header, header=%s query=%s groupID=%s",
			logmask.Pubkey(pubkey), logmask.Pubkey(queryPubkey), groupID)
		response.Error(ctx, xerror.JoinGroupPubkeyMismatchError)
		return
	}
	pubkey = strings.ToLower(pubkey)

	createdAt, parseErr := strconv.ParseInt(createdAtStr, 10, 64)
	if parseErr != nil {
		response.Error(ctx, xerror.RequestParamsFormatError)
		return
	}

	apiCtx := apicontext.NewApiContext(ctx)

	var resData interface{}
	var resultCode int
	var err error

	if resData, resultCode, err = c.QRCodeJoinGroupService.JoinGroupByQRCode(apiCtx, groupID, createdAt, sharedPubkey, sig, pubkey); err != nil {
		response.LogError(log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId()), err,
			"[JOIN_GROUP_QRCODE] failed, groupID=%s pubkey=%s", groupID, logmask.Pubkey(pubkey))
		response.Error(ctx, err)
		return
	} else {
		var msg string
		if resultCode == 0 {
			msg = "getSessionKeysSuccess"
		}
		response.Success(ctx, resData, 0, msg)
		return
	}
}

// LeaveGroup godoc
// @Summary Leave a group
// @Description Allows a member to leave a group and modify the latest flag of the membership record to false
// @Tags group
// @Produce json
func (c *GroupChatController) LeaveGroup(ctx *gin.Context) {
	groupID := ctx.Query("groupId")
	pubkey := ctx.GetHeader("Pubkey")

	if groupID == "" || pubkey == "" {
		response.Error(ctx, xerror.InvalidRequestHeaderError)
		return
	}

	apiCtx := apicontext.NewApiContext(ctx)
	resultCode, err := c.QRCodeJoinGroupService.LeaveGroup(apiCtx, groupID, pubkey)
	if err != nil {
		response.LogError(log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId()), err, "[LEAVE_GROUP] failed, groupID=%s pubkey=%s", groupID, logmask.Pubkey(pubkey))
		response.Error(ctx, err)
		return
	}

	response.Success[interface{}](ctx, nil, resultCode, "leaveGroupSuccess")
}

// GetGenPubkey godoc
// @Summary Retrieve session keys
// @Description Get the list of session keys for a user.
// @Description - If 'group_id' is provided, returns session keys for that group.
// @Description - If 'group_id' is not provided, returns session keys for all groups the user belongs to.
// @Tags session
// @Produce json
// @Param pubkey header string true "Public Key"
// @Param group_id query string false "Group ID"
// @Success 200 {object} res.Result[res.GetGenPubkeyByGroupId]
// @Failure 4708 {object} xerror.Error "No generated public key found for the group"
// @Router /api/v1/gen-pubkey [get]
func (c *GroupChatController) GetGenPubkey(ctx *gin.Context) {
	pubkey := ctx.GetHeader("Pubkey")
	if pubkey == "" {
		response.Error(ctx, xerror.InvalidRequestHeaderError)
		return
	}

	groupID := ctx.Query("groupId")

	apiCtx := apicontext.NewApiContext(ctx)

	resData, resultCode, err := c.GetSessionKeysService.GetGenPubkeyByGroupId(apiCtx, groupID)

	if err != nil {
		response.LogError(log.WithTraceIds(apiCtx.GetTraceId(), apiCtx.GetRootTraceId()), err, "[GET_GEN_PUBKEY] failed, groupID=%s", groupID)
		response.Error(ctx, err)
		return
	}

	response.Success(ctx, resData, resultCode, "getGenPubkeySuccess")
}
