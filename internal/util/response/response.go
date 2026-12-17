package response

import (
	"errors"
	"net/http"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

// Success  response
func Success[T any](c *gin.Context, data T, code int, msg string) {
	r := res.Result[T]{}

	r.Data = data
	r.Msg = msg
	r.Code = code
	c.JSON(http.StatusOK, r)
}

func GetVerifiedUsersSuccess[T any](c *gin.Context, data T) {
	c.JSON(http.StatusOK, data)
}

func GetVerifiedUsersError(c *gin.Context, err error) {
	c.JSON(http.StatusOK, []struct{}{}) // return an empty array
}

// Error response
func Error(c *gin.Context, err error) {
	r := res.Result[any]{}

	var e *xerror.Error
	switch {
	case errors.As(err, &e):
		r.Msg = e.Msg
		r.Code = e.Code

	case errors.Is(err, jwt.ErrTokenExpired):
		r.Msg = "token has expired"
		r.Code = xerror.AccessTokenValidateError.Code

	case errors.Is(err, jwt.ErrTokenNotValidYet):
		r.Msg = "token is not yet valid"
		r.Code = xerror.AccessTokenValidateError.Code

	case errors.Is(err, jwt.ErrTokenMalformed):
		r.Msg = "token format is invalid"
		r.Code = xerror.AccessTokenValidateError.Code

	case errors.Is(err, jwt.ErrTokenSignatureInvalid):
		r.Msg = "token signature is invalid"
		r.Code = xerror.AccessTokenValidateError.Code

	case errors.Is(err, jwt.ErrTokenUnverifiable):
		r.Msg = "token cannot be verified"
		r.Code = xerror.AccessTokenValidateError.Code

	default:
		r.Msg = xerror.InternalServerError.Msg
		r.Code = xerror.InternalServerError.Code
	}

	r.Data = nil
	c.JSON(http.StatusOK, r)
}
