package controller

import (
	"bytes"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"halo-canvas/internal/middleware"
	filecontract "halo-canvas/internal/module/file/contract"
	"halo-canvas/internal/module/file/dto"
	"halo-canvas/internal/module/file/service"
	systemcontract "halo-canvas/internal/module/system/contract"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/response"
)

type Handler struct {
	svc         *service.Service
	access      *middleware.Access
	audit       systemcontract.AuditRecorder
	appBaseURL  string
	maxFileSize int64
}

func NewHandler(
	svc *service.Service,
	access *middleware.Access,
	audit systemcontract.AuditRecorder,
	appBaseURL string,
	maxFileSize int64,
) *Handler {
	if maxFileSize <= 0 {
		maxFileSize = 100 << 20
	}
	return &Handler{
		svc:         svc,
		access:      access,
		audit:       audit,
		appBaseURL:  strings.TrimRight(strings.TrimSpace(appBaseURL), "/"),
		maxFileSize: maxFileSize,
	}
}

func (h *Handler) resolveRequestBaseURL(c *gin.Context) string {
	if c != nil && c.Request != nil && strings.TrimSpace(c.Request.Host) != "" {
		proto := strings.TrimSpace(c.GetHeader("X-Forwarded-Proto"))
		if idx := strings.IndexByte(proto, ','); idx > 0 {
			proto = strings.TrimSpace(proto[:idx])
		}
		if proto == "" {
			if c.Request.TLS != nil {
				proto = "https"
			} else {
				proto = "http"
			}
		}
		return proto + "://" + strings.TrimSpace(c.Request.Host)
	}
	return h.appBaseURL
}

func paginateSlice[T any](c *gin.Context, all []T) {
	page, pageSize, offset := response.ParsePage(c)
	total := int64(len(all))
	if offset >= len(all) {
		response.Page(c, []T{}, total, page, pageSize)
		return
	}
	end := offset + pageSize
	if end > len(all) {
		end = len(all)
	}
	response.Page(c, all[offset:end], total, page, pageSize)
}

func (h *Handler) PutLocalObject(c *gin.Context) {
	reg := h.svc.Storage()
	if reg == nil {
		response.Fail(c, errs.New(errs.CodeInternal, http.StatusInternalServerError, nil))
		return
	}
	key := c.Query("key")
	ctHeader := c.Query("ct")
	exp, _ := strconv.ParseInt(c.Query("exp"), 10, 64)
	sig := c.Query("sig")
	if !reg.VerifyLocalLink(http.MethodPut, key, ctHeader, exp, sig, time.Now()) {
		response.Fail(c, errs.Forbidden(errs.CodeForbidden))
		return
	}
	localDrv, err := reg.For("local")
	if err != nil {
		response.Fail(c, errs.New(errs.CodeInternal, http.StatusInternalServerError, nil))
		return
	}
	if err := localDrv.Put(key, ctHeader, io.LimitReader(c.Request.Body, h.maxFileSize)); err != nil {
		response.Fail(c, errs.BadRequest())
		return
	}
	response.OK(c, dto.ObjectPutResponse{ObjectKey: key})
}

func (h *Handler) GetLocalObject(c *gin.Context) {
	reg := h.svc.Storage()
	if reg == nil {
		response.Fail(c, errs.NotFound())
		return
	}
	key := c.Query("key")
	exp, _ := strconv.ParseInt(c.Query("exp"), 10, 64)
	sig := c.Query("sig")
	if !reg.VerifyLocalLink(http.MethodGet, key, "", exp, sig, time.Now()) {
		response.Fail(c, errs.Forbidden(errs.CodeForbidden))
		return
	}
	localDrv, err := reg.For("local")
	if err != nil {
		response.Fail(c, errs.NotFound())
		return
	}
	data, err := localDrv.Read(key)
	if err != nil {
		response.Fail(c, errs.NotFound())
		return
	}
	contentType := mime.TypeByExtension(strings.ToLower(filepath.Ext(key)))
	if contentType == "" {
		contentType = http.DetectContentType(data)
	}
	c.Header("Content-Type", contentType)
	http.ServeContent(c.Writer, c.Request, filepath.Base(key), time.Time{}, bytes.NewReader(data))
}

func (h *Handler) GetSignedFile(c *gin.Context) {
	fileID := c.Param("fileId")
	if !h.svc.VerifySignedAccess(fileID, c.Query("exp"), c.Query("sig")) {
		response.Fail(c, errs.Forbidden(errs.CodeForbidden))
		return
	}
	meta, raw, redirectURL, err := h.svc.ReadFileContent(c.Request.Context(), fileID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if redirectURL != "" {
		c.Redirect(http.StatusFound, redirectURL)
		return
	}
	if meta.ContentType != "" {
		c.Header("Content-Type", meta.ContentType)
	}
	http.ServeContent(c.Writer, c.Request, meta.Name, meta.CreatedAt, bytes.NewReader(raw))
}

func (h *Handler) GetMyFileTree(c *gin.Context) {
	actor, ok := middleware.Actor(c)
	if !ok {
		response.Fail(c, errs.Unauthorized())
		return
	}
	tree, err := h.svc.BuildFileTree(c.Request.Context(), actor.UserID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, tree)
}

func (h *Handler) ListMyFiles(c *gin.Context) {
	actor, ok := middleware.Actor(c)
	if !ok {
		response.Fail(c, errs.Unauthorized())
		return
	}
	list, err := h.svc.ListFiles(c.Request.Context(), actor.UserID, c.Query("scene"), c.Query("folder"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, list)
}

func (h *Handler) UploadFile(c *gin.Context) {
	actor, ok := middleware.Actor(c)
	if !ok {
		response.Fail(c, errs.Unauthorized())
		return
	}
	rawCT := strings.ToLower(strings.TrimSpace(c.GetHeader("Content-Type")))
	if idx := strings.IndexByte(rawCT, ';'); idx > 0 {
		rawCT = strings.TrimSpace(rawCT[:idx])
	}
	var maxBytes int64
	switch {
	case strings.HasPrefix(rawCT, "image/"):
		maxBytes = 20 << 20
	case strings.HasPrefix(rawCT, "video/"), strings.HasPrefix(rawCT, "audio/"):
		maxBytes = 100 << 20
	default:
		response.Fail(c, errs.Forbidden(errs.CodePresignLimitExceeded, map[string]string{"max_mb": "20"}))
		return
	}
	data, err := io.ReadAll(io.LimitReader(c.Request.Body, maxBytes+1))
	if err != nil || len(data) == 0 {
		response.Fail(c, errs.BadRequest())
		return
	}
	if int64(len(data)) > maxBytes {
		response.Fail(c, errs.Forbidden(errs.CodePresignLimitExceeded, map[string]string{
			"max_mb": strconv.FormatInt(maxBytes/(1024*1024), 10),
		}))
		return
	}
	scene := strings.TrimSpace(c.GetHeader("X-File-Scene"))
	if scene == "" {
		scene = filecontract.SceneTemp30D
	}
	folder := strings.TrimSpace(c.GetHeader("X-File-Folder"))
	if folder == "" {
		folder = "/references"
	}
	fileName := strings.TrimSpace(c.GetHeader("X-File-Name"))
	if fileName == "" {
		ext := "bin"
		if parts := strings.Split(rawCT, "/"); len(parts) == 2 && parts[1] != "" {
			ext = parts[1]
		}
		fileName = "upload_" + strconv.FormatInt(time.Now().UnixMilli(), 10) + "." + ext
	}
	saved, err := h.svc.SaveFile(c.Request.Context(), filecontract.SaveFileInput{
		UserID:      actor.UserID,
		UserPhone:   actor.Phone,
		Scene:       scene,
		FolderPath:  folder,
		FileName:    fileName,
		ContentType: rawCT,
		Data:        data,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	reqBase := h.resolveRequestBaseURL(c)
	publicURL := reqBase + saved.SignedURL
	if saved.Storage != "local" && h.svc.Storage() != nil {
		if drv, dErr := h.svc.Storage().For(saved.Storage); dErr == nil {
			if directURL, ok := drv.SignedGetURL(saved.ObjectKey, 4*time.Hour); ok && directURL != "" {
				publicURL = directURL
			}
		}
	}
	response.OK(c, dto.UploadFileResponse{
		FileID:      saved.ID,
		UserID:      saved.UserID,
		UserPhone:   saved.UserPhone,
		Scene:       saved.Scene,
		FolderPath:  saved.FolderPath,
		Storage:     saved.Storage,
		ObjectKey:   saved.ObjectKey,
		Name:        saved.Name,
		ContentType: saved.ContentType,
		SizeBytes:   saved.SizeBytes,
		SignedURL:   saved.SignedURL,
		PublicURL:   publicURL,
		ExpiresAt:   saved.ExpiresAt,
		CreatedAt:   saved.CreatedAt,
	})
}

func (h *Handler) DeleteMyFile(c *gin.Context) {
	actor, ok := middleware.Actor(c)
	if !ok {
		response.Fail(c, errs.Unauthorized())
		return
	}
	if err := h.svc.DeleteFile(c.Request.Context(), actor.UserID, false, c.Param("fileId")); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, dto.DeleteFileResponse{Deleted: true})
}

func (h *Handler) AdminGetFileTree(c *gin.Context) {
	ownerFilter := strings.TrimSpace(c.Query("user_id"))
	if ownerFilter == "" {
		ownerFilter = strings.TrimSpace(c.Query("phone"))
	}
	tree, err := h.svc.BuildFileTree(c.Request.Context(), ownerFilter)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, tree)
}

func (h *Handler) AdminListFiles(c *gin.Context) {
	ownerFilter := strings.TrimSpace(c.Query("user_id"))
	if ownerFilter == "" {
		ownerFilter = strings.TrimSpace(c.Query("phone"))
	}
	scene := strings.TrimSpace(c.Query("scene"))
	folder := strings.TrimSpace(c.Query("folder"))
	if folder == "" {
		folder = strings.TrimSpace(c.Query("prefix"))
	}
	// TreeView node keys look like "scene:temp30d" or "scene:/generated"
	if scene == "" && strings.Contains(folder, ":") {
		parts := strings.SplitN(folder, ":", 2)
		scene = strings.TrimSpace(parts[0])
		if rest := strings.TrimSpace(parts[1]); strings.HasPrefix(rest, "/") {
			folder = rest
		} else {
			folder = ""
		}
	}
	list, err := h.svc.ListFiles(c.Request.Context(), ownerFilter, scene, folder)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if kw := strings.ToLower(strings.TrimSpace(c.Query("keyword"))); kw != "" {
		filtered := make([]filecontract.FileRecord, 0, len(list))
		for _, f := range list {
			if strings.Contains(strings.ToLower(f.Name), kw) ||
				strings.Contains(strings.ToLower(f.ObjectKey), kw) ||
				strings.Contains(strings.ToLower(f.UserID), kw) ||
				strings.Contains(strings.ToLower(f.UserPhone), kw) {
				filtered = append(filtered, f)
			}
		}
		list = filtered
	}
	paginateSlice(c, list)
}

func (h *Handler) AdminDeleteFile(c *gin.Context) {
	actor, _ := middleware.Actor(c)
	fileID := c.Param("fileId")
	if err := h.svc.DeleteFile(c.Request.Context(), actor.UserID, true, fileID); err != nil {
		response.Fail(c, err)
		return
	}
	if h.audit != nil {
		h.audit.RecordAudit(c.Request.Context(), actor.UserID, actor.Phone, "delete_unified_file", "upload_file", fileID, c.ClientIP(), nil)
	}
	response.OK(c, dto.DeleteFileResponse{Deleted: true, FileID: fileID})
}
