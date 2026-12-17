package req

type GetGroupKeysParams struct {
	GroupID string `form:"groupId" binding:"required"`
}
