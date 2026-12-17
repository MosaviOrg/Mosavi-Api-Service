package request

import (
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"reflect"
	"strings"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/xerror"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
)

func BodyParse[R any](c *gin.Context) (req R, err error) {
	// Use ShouldBind rather than Bind: a Bind failure calls AbortWithStatus(400) and writes the response header immediately,
	// causing the HTTP 200 of the later response.Error to be overwritten with 400, violating the "errors are uniformly HTTP 200 + body code" convention.
	if err = c.ShouldBind(&req); err != nil {
		log.Debugf("request body bind failed: %v", err)
		return req, xerror.RequestParamsFormatError
	}
	if err = validator.New().Struct(&req); err != nil {
		log.Debugf("request body validation failed: %v", err)
		return req, xerror.RequestParamsValidateError
	}
	return
}

func QueryParser[R any](c *gin.Context) (req R, err error) {
	// Use ShouldBindQuery rather than BindQuery: a BindQuery failure calls AbortWithError(400) and writes the response header immediately,
	// causing the HTTP 200 of the later response.Error to be overwritten with 400, violating the "errors are uniformly HTTP 200 + body code" convention.
	if err = c.ShouldBindQuery(&req); err != nil {
		return req, xerror.RequestParamsFormatError
	}
	if err = validator.New().Struct(&req); err != nil {
		return req, xerror.RequestParamsValidateError
	}
	return
}

func PathParamsParser[R any](c *gin.Context) (req R, err error) {
	for i := 0; i < reflect.TypeOf(req).NumField(); i++ {
		fieldName := reflect.TypeOf(req).Field(i).Tag.Get("param")
		fieldValue := c.Param(fieldName)
		reflect.ValueOf(&req).Elem().Field(i).SetString(fieldValue)
	}

	if err = validator.New().Struct(req); err != nil {
		return req, xerror.RequestParamsValidateError
	}

	return req, nil
}

func MultipartFormParse[R any](c *gin.Context, jsonDataField string, fileField string) (req R, file *multipart.FileHeader, err error) {
	jsonData := c.PostForm(jsonDataField) // get the JSON string data
	if jsonData == "" {
		return req, nil, xerror.MultipartFormReqJsonDataError // parse the JSON string into req
	}
	err = json.Unmarshal([]byte(jsonData), &req)
	if err != nil {
		return req, nil, xerror.MultipartFormReqJsonParseError
	}
	file, err = c.FormFile(fileField) // get the file
	if err != nil {
		return req, nil, xerror.MultipartFormReqFileError
	}

	return req, file, nil
}

func MultipartFormFieldParse[R any](c *gin.Context) (req R, err error) {
	if err := c.ShouldBind(&req); err != nil {
		var unmarshalTypeError *json.UnmarshalTypeError
		var validationErrs validator.ValidationErrors

		if errors.As(err, &unmarshalTypeError) {
			detailedError := xerror.New(
				fmt.Sprintf("JSON unmarshal error: expected type for '%s' is '%s', but received value of type '%s'",
					unmarshalTypeError.Field, unmarshalTypeError.Type, unmarshalTypeError.Value),
				xerror.RequestParamsValidateError.Code)
			return req, detailedError
		}

		if errors.As(err, &validationErrs) {
			var errMegs []string
			for _, vErr := range validationErrs {
				errMsg := fmt.Sprintf("Field error for '%s': %s", vErr.Field(), vErr.ActualTag())
				errMegs = append(errMegs, errMsg)
			}
			fullErrMsg := strings.Join(errMegs, ", ")
			validationError := xerror.New(fullErrMsg, xerror.RequestParamsValidateError.Code)
			return req, validationError
		}

		return req, xerror.RequestParamsValidateError
	}
	return req, nil
}
