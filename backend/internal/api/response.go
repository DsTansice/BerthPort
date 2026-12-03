package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"berthport/internal/service"
)

// 业务错误码，见 docs/架构说明.md 5.1
const (
	CodeOK         = 0
	CodeBadRequest = 40001
	CodeUnauthed   = 40101
	CodeNotFound   = 40401
	CodeConflict   = 40901
	CodeParseFail  = 42201
	CodeInternal   = 50001
	CodeCoreError  = 50301
)

type Response struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, Response{Code: CodeOK, Message: "ok", Data: data})
}

func Fail(c *gin.Context, status, code int, msg string) {
	c.AbortWithStatusJSON(status, Response{Code: code, Message: msg})
}

// FailErr 把 service 错误映射为响应；未知错误记录日志并返回 500
func FailErr(c *gin.Context, err error) {
	var se *service.Error
	if errors.As(err, &se) {
		switch se.Kind {
		case service.KindInvalid:
			Fail(c, http.StatusBadRequest, CodeBadRequest, se.Msg)
		case service.KindNotFound:
			Fail(c, http.StatusNotFound, CodeNotFound, se.Msg)
		case service.KindConflict:
			Fail(c, http.StatusConflict, CodeConflict, se.Msg)
		case service.KindParse:
			Fail(c, http.StatusUnprocessableEntity, CodeParseFail, se.Msg)
		default:
			Fail(c, http.StatusInternalServerError, CodeInternal, se.Msg)
		}
		return
	}
	slog.Error("request failed", "method", c.Request.Method, "path", c.FullPath(), "err", err)
	Fail(c, http.StatusInternalServerError, CodeInternal, "内部错误: "+err.Error())
}

// bind 绑定 JSON 请求体，失败时直接写入 400 响应
func bind(c *gin.Context, v any) bool {
	if err := c.ShouldBindJSON(v); err != nil {
		Fail(c, http.StatusBadRequest, CodeBadRequest, "请求参数错误: "+err.Error())
		return false
	}
	return true
}

func bindQuery(c *gin.Context, v any) bool {
	if err := c.ShouldBindQuery(v); err != nil {
		Fail(c, http.StatusBadRequest, CodeBadRequest, "查询参数错误: "+err.Error())
		return false
	}
	return true
}

// idParam 读取路径参数 :id
func idParam(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		Fail(c, http.StatusBadRequest, CodeBadRequest, "无效的 ID")
		return 0, false
	}
	return uint(id), true
}

// respond 统一处理 (data, err) 形式的返回
func respond(c *gin.Context, data any, err error) {
	if err != nil {
		FailErr(c, err)
		return
	}
	OK(c, data)
}
