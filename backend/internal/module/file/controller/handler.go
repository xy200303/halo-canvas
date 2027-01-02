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

func (h *Handler) resolveRequestBaseURL() string {
	return h.appBaseURL
}

var blockedUploadContentTypes = map[string]bool{
	"image/svg+xml":         true,
	"image/svg":             true,
	"text/html":             true,
	"application/xhtml+xml": true,
	"text/xml":              true,
	"application/xml":       true,
	"text/javascript":       true,
	"application/javascript": true,
}

var blockedUploadExtensions = map[string]bool{
	".svg":   true,
	".svgz":  true,
	".html":  true,
	".htm":   true,
	".xhtml": true,
	".xml":   true,
	".shtml": true,
	".mhtml": true,
}

var inlineSafeRasterTypes = map[string]bool{
	"image/png":                true,
	"image/jpeg":               true,
	"image/jpg":                true,
	"image/webp":               true,
	"image/gif":                true,
	"image/avif":               true,
	"image/bmp":                true,
	"image/x-icon":             true,
	"image/vnd.microsoft.icon": true,
}

func normalizeBaseContentType(raw string) string {
	ct := strings.ToLower(strings.TrimSpace(raw))
	if idx := strings.IndexByte(ct, ';'); idx >= 0 {
		ct = strings.TrimSpace(ct[:idx])
	}
	return ct
}

func hasBlockedExtension(fileName string) bool {
	cleaned := strings.ToLower(strings.TrimRight(strings.TrimSpace(fileName), ". "))
	if cleaned == "" {
		return false
	}
	base := filepath.Base(cleaned)
	for _, part := range strings.Split(base, ".")[1:] {
		if blockedUploadExtensions["."+part] {
			return true
		}
	}
	return blockedUploadExtensions[filepath.Ext(cleaned)]
}

func hasMarkupMagicBytes(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	limit := len(data)
	if limit > 1024 {
		limit = 1024
	}
	head := data[:limit]
	head = bytes.TrimPrefix(head, []byte{0xEF, 0xBB, 0xBF})
	head = bytes.TrimLeft(head, " \t\r\n\x00")
	lower := bytes.ToLower(head)
	if bytes.HasPrefix(lower, []byte("<svg")) ||
		bytes.HasPrefix(lower, []byte("<html")) ||
		bytes.HasPrefix(lower, []byte("<!doctype html")) ||
		bytes.HasPrefix(lower, []byte("<!doctype svg")) ||
		bytes.HasPrefix(lower, []byte("<?xml")) ||
		bytes.HasPrefix(lower, []byte("<script")) ||
		bytes.Contains(lower, []byte("<svg")) ||
		bytes.Contains(lower, []byte("<html")) ||
		bytes.Contains(lower, []byte("<script")) {
		return true
	}
	sniffed := normalizeBaseContentType(http.DetectContentType(data))
	return blockedUploadContentTypes[sniffed] || strings.Contains(sniffed, "svg") || strings.Contains(sniffed, "html")
}

func isDangerousMarkupFile(contentType, fileName string, data []byte) bool {
	baseCT := normalizeBaseContentType(contentType)
	if blockedUploadContentTypes[baseCT] || strings.Contains(baseCT, "svg") || strings.Contains(baseCT, "html") || strings.Contains(baseCT, "xml") {
		return true
	}
	if hasBlockedExtension(fileName) {
		return true
	}
	return hasMarkupMagicBytes(data)
}

func isInlineSafeContent(contentType, fileName string, data []byte) bool {
	if isDangerousMarkupFile(contentType, fileName, data) {
		return false
	}
	baseCT := normalizeBaseContentType(contentType)
	if inlineSafeRasterTypes[baseCT] || baseCT == "application/pdf" {
		return true
	}
	return strings.HasPrefix(baseCT, "video/") || strings.HasPrefix(baseCT, "audio/")
}

func applySafeServeHeaders(c *gin.Context, contentType, fileName string, data []byte) {
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Security-Policy", "sandbox; default-src 'none'; img-src 'self' data:; media-src 'self'; style-src 'unsafe-inline'")
	baseCT := normalizeBaseContentType(contentType)
	if isDangerousMarkupFile(baseCT, fileName, data) {
		c.Header("Content-Type", "application/octet-stream")
	} else if contentType != "" {
		c.Header("Content-Type", contentType)
	}
	if !isInlineSafeContent(baseCT, fileName, data) {
		safeName := strings.Map(func(r rune) rune {
			if r == '"' || r == '\\' || r == '\r' || r == '\n' {
				return '_'
			}
			return r
		}, filepath.Base(strings.TrimSpace(fileName)))
		if safeName == "" || safeName == "." || safeName == "/" {
			c.Header("Content-Disposition", "attachment")
		} else if disp := mime.FormatMediaType("attachment", map[string]string{"filename": safeName}); disp != "" {
			c.Header("Content-Disposition", disp)
		} else {
			c.Header("Content-Disposition", "attachment")
		}
	}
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
	applySafeServeHeaders(c, contentType, filepath.Base(key), data)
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
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Content-Security-Policy", "sandbox; default-src 'none'; img-src 'self' data:; media-src 'self'; style-src 'unsafe-inline'")
		c.Redirect(http.StatusFound, redirectURL)
		return
	}
	applySafeServeHeaders(c, meta.ContentType, meta.Name, raw)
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
	rawCT := normalizeBaseContentType(c.GetHeader("Content-Type"))
	if blockedUploadContentTypes[rawCT] || strings.Contains(rawCT, "svg") || strings.Contains(rawCT, "html") || strings.Contains(rawCT, "xml") {
		response.Fail(c, errs.BadRequest())
		return
	}
	scene := strings.ToLower(strings.TrimSpace(c.GetHeader("X-File-Scene")))
	if scene == "" {
		scene = filecontract.SceneTemp30D
	}
	switch scene {
	case filecontract.SceneTemp30D, filecontract.SceneCommunity, filecontract.SceneAvatar:
	default:
		response.Fail(c, errs.Forbidden(errs.CodeForbidden))
		return
	}
	rawFileName := strings.TrimSpace(c.GetHeader("X-File-Name"))
	if hasBlockedExtension(rawFileName) {
		response.Fail(c, errs.BadRequest())
		return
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
	folder := strings.TrimSpace(c.GetHeader("X-File-Folder"))
	if folder == "" {
		folder = "/references"
	}
	fileName := rawFileName
	if fileName == "" {
		ext := "bin"
		if parts := strings.Split(rawCT, "/"); len(parts) == 2 && parts[1] != "" {
			ext = parts[1]
		}
		fileName = "upload_" + strconv.FormatInt(time.Now().UnixMilli(), 10) + "." + ext
	}
	if isDangerousMarkupFile(rawCT, fileName, data) {
		response.Fail(c, errs.BadRequest())
		return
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
	reqBase := h.resolveRequestBaseURL()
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
