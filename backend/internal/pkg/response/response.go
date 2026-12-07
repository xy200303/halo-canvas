package response

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/i18n"
)

const (
	CtxKeyLocale    = "halo_locale"
	CtxKeyRequestID = "halo_request_id"
	MaxPageSize     = 200
)

type Envelope struct {
	OK        bool              `json:"ok"`
	Code      string            `json:"code"`
	Message   string            `json:"message"`
	Params    map[string]string `json:"params,omitempty"`
	RequestID string            `json:"request_id,omitempty"`
	Data      any               `json:"data,omitempty"`
}

type PageResult[T any] struct {
	List     []T   `json:"list"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
}

func Locale(c *gin.Context) string {
	if v, ok := c.Get(CtxKeyLocale); ok {
		if s, ok := v.(string); ok && s != "" {
			return s
		}
	}
	return i18n.LocaleZhCN
}

func ParsePage(c *gin.Context) (page int, pageSize int, offset int) {
	page, _ = strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	pageSize, _ = strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > MaxPageSize {
		pageSize = MaxPageSize
	}
	return page, pageSize, (page - 1) * pageSize
}

func OK(c *gin.Context, data any) {
	loc := Locale(c)
	c.JSON(http.StatusOK, Envelope{
		OK:        true,
		Code:      "OK",
		Message:   i18n.T(loc, "OK", nil),
		RequestID: c.GetString(CtxKeyRequestID),
		Data:      data,
	})
}

func Accepted(c *gin.Context, data any) {
	loc := Locale(c)
	c.JSON(http.StatusAccepted, Envelope{
		OK:        true,
		Code:      "OK",
		Message:   i18n.T(loc, "OK", nil),
		RequestID: c.GetString(CtxKeyRequestID),
		Data:      data,
	})
}

func Page[T any](c *gin.Context, list []T, total int64, page, pageSize int) {
	if list == nil {
		list = []T{}
	}
	OK(c, PageResult[T]{
		List:     list,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	})
}

func Fail(c *gin.Context, err error) {
	loc := Locale(c)
	var appErr *errs.AppError
	if errors.As(err, &appErr) {
		c.JSON(appErr.HTTPStatus, Envelope{
			OK:        false,
			Code:      appErr.Code,
			Message:   i18n.T(loc, appErr.Code, appErr.Params),
			Params:    appErr.Params,
			RequestID: c.GetString(CtxKeyRequestID),
		})
		return
	}
	c.JSON(http.StatusInternalServerError, Envelope{
		OK:        false,
		Code:      errs.CodeInternal,
		Message:   i18n.T(loc, errs.CodeInternal, nil),
		RequestID: c.GetString(CtxKeyRequestID),
	})
}
