package service

import (
	"bytes"
	"context"
	"path"
	"sort"
	"strings"
	"time"

	"halo-canvas/internal/infrastructure/storage"
	filecontract "halo-canvas/internal/module/file/contract"
	iamcontract "halo-canvas/internal/module/iam/contract"
	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/filelink"
	"halo-canvas/internal/shared/uuidv7"
)

var validScenes = map[string]string{
	filecontract.SceneCanvasJSON: "画布拓扑快照 (/canvas_json)",
	filecontract.SceneTemp30D:    "30天生成原片缓存 (/temp30d)",
	filecontract.SceneCommunity:  "社区共享画布封面 (/community)",
	filecontract.SceneAvatar:     "用户头像资产 (/avatar)",
	filecontract.SceneInvoice:    "电子发票归档 (/invoice)",
	filecontract.SceneRelease:    "客户端版本包 (/release)",
}

// Store 抽象文件元数据持久化访问，由 file/model 实现注入。
type Store interface {
	Save(ctx context.Context, rec filecontract.FileRecord) error
	GetByID(ctx context.Context, fileID string) (*filecontract.FileRecord, error)
	List(ctx context.Context, ownerUserID, ownerPhone, scene, folderPrefix string) ([]filecontract.FileRecord, error)
	Delete(ctx context.Context, fileID string) error
}

type Service struct {
	store   Store
	storage *storage.Registry
	signer  *filelink.Signer
	users   iamcontract.Directory
}

var _ filecontract.Service = (*Service)(nil)

func New(store Store, storageReg *storage.Registry, linkSecret string, users iamcontract.Directory) *Service {
	return &Service{
		store:   store,
		storage: storageReg,
		signer:  filelink.NewSigner(linkSecret, 4*time.Hour),
		users:   users,
	}
}

func (s *Service) Storage() *storage.Registry {
	return s.storage
}

func NormalizeScene(raw string) string {
	sc := strings.ToLower(strings.TrimSpace(raw))
	if _, ok := validScenes[sc]; ok {
		return sc
	}
	return filecontract.SceneTemp30D
}

func NormalizeFolderPath(raw string) string {
	cleaned := path.Clean("/" + strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/")))
	if cleaned == "." || cleaned == "" {
		return "/"
	}
	return cleaned
}

func (s *Service) SignedURL(fileID string) string {
	return s.signer.Signed(fileID)
}

func (s *Service) VerifySignedAccess(fileID, exp, sig string) bool {
	return s.signer.Verify(fileID, exp, sig)
}

func (s *Service) withSignedURL(rec filecontract.FileRecord) filecontract.FileRecord {
	rec.SignedURL = s.SignedURL(rec.ID)
	return rec
}

func (s *Service) resolveOwner(ctx context.Context, userID, userPhone string) (resolvedID, resolvedPhone string) {
	resolvedID = strings.TrimSpace(userID)
	resolvedPhone = strings.TrimSpace(userPhone)
	if resolvedID == "" && resolvedPhone != "" {
		if uuidv7.IsValid(resolvedPhone) {
			resolvedID = resolvedPhone
			resolvedPhone = ""
		} else if s.users != nil {
			if u, err := s.users.FindUser(ctx, resolvedPhone); err == nil && u != nil {
				resolvedID = u.ID
				resolvedPhone = u.Phone
			}
		}
	}
	if resolvedPhone == "" && resolvedID != "" && s.users != nil {
		if u, err := s.users.FindUser(ctx, resolvedID); err == nil && u != nil {
			resolvedPhone = u.Phone
		}
	}
	return resolvedID, resolvedPhone
}

// SaveFile 使用标准 36 字符 UUIDv7 作为文件主键，并将字节流写入纯 ASCII 对象键。
func (s *Service) SaveFile(ctx context.Context, in filecontract.SaveFileInput) (*filecontract.FileRecord, error) {
	if len(in.Data) == 0 || s.storage == nil {
		return nil, errs.BadRequest()
	}
	scene := NormalizeScene(in.Scene)
	folder := NormalizeFolderPath(in.FolderPath)
	fileID := uuidv7.New()
	name := strings.TrimSpace(in.FileName)
	if name == "" {
		name = fileID + ".bin"
	}
	ct := strings.TrimSpace(in.ContentType)
	if ct == "" {
		ct = "application/octet-stream"
	}

	userID, userPhone := s.resolveOwner(ctx, in.UserID, in.UserPhone)
	ownerSegment := userID
	if ownerSegment == "" {
		ownerSegment = userPhone
	}

	drv := s.storage.Default()
	objKey := storage.BuildASCIIObjectKey(scene, ownerSegment, uuidv7.Compact(), name)
	if err := drv.Put(objKey, ct, bytes.NewReader(in.Data)); err != nil {
		return nil, err
	}

	var expPtr *time.Time
	now := time.Now()
	if in.TTL > 0 {
		exp := now.Add(in.TTL)
		expPtr = &exp
	} else if scene == filecontract.SceneTemp30D {
		exp := now.Add(30 * 24 * time.Hour)
		expPtr = &exp
	}

	rec := filecontract.FileRecord{
		ID:          fileID,
		UserID:      userID,
		UserPhone:   userPhone,
		Scene:       scene,
		FolderPath:  folder,
		Storage:     drv.Name(),
		ObjectKey:   objKey,
		Name:        name,
		ContentType: ct,
		SizeBytes:   int64(len(in.Data)),
		SHA256Hex:   storage.SHA256Hex(in.Data),
		ExpiresAt:   expPtr,
		CreatedAt:   now,
	}

	if err := s.store.Save(ctx, rec); err != nil {
		_ = drv.Delete(objKey)
		return nil, err
	}
	out := s.withSignedURL(rec)
	return &out, nil
}

func isFileExpired(rec *filecontract.FileRecord, now time.Time) bool {
	return rec != nil && rec.ExpiresAt != nil && !rec.ExpiresAt.After(now)
}

func (s *Service) GetFileMeta(ctx context.Context, fileID string) (*filecontract.FileRecord, error) {
	rec, err := s.store.GetByID(ctx, strings.TrimSpace(fileID))
	if err != nil || rec == nil || isFileExpired(rec, time.Now()) {
		return nil, errs.NotFound()
	}
	out := s.withSignedURL(*rec)
	return &out, nil
}

// ReadFileContent 严格按上传时持久化的 Storage 驱动读取内容或签发云存储临时跳转链接。
func (s *Service) ReadFileContent(ctx context.Context, fileID string) (*filecontract.FileRecord, []byte, string, error) {
	rec, err := s.store.GetByID(ctx, strings.TrimSpace(fileID))
	if err != nil || rec == nil || isFileExpired(rec, time.Now()) {
		return nil, nil, "", errs.NotFound()
	}
	meta := s.withSignedURL(*rec)
	drv, err := s.storage.For(rec.Storage)
	if err != nil {
		return nil, nil, "", errs.NotFound()
	}
	if rec.Storage != "local" {
		if cloudURL, ok := drv.SignedGetURL(rec.ObjectKey, 15*time.Minute); ok {
			return &meta, nil, cloudURL, nil
		}
	}
	raw, err := drv.Read(rec.ObjectKey)
	if err != nil {
		return nil, nil, "", errs.NotFound()
	}
	return &meta, raw, "", nil
}

func (s *Service) ListFiles(ctx context.Context, ownerUserID, scene, folderPrefix string) ([]filecontract.FileRecord, error) {
	rawOwner := strings.TrimSpace(ownerUserID)
	resolvedID := ""
	resolvedPhone := ""
	if rawOwner != "" {
		if uuidv7.IsValid(rawOwner) {
			resolvedID = rawOwner
		} else {
			resolvedPhone = rawOwner
			if s.users != nil {
				if u, err := s.users.FindUser(ctx, rawOwner); err == nil && u != nil {
					resolvedID = u.ID
				}
			}
		}
	}
	scene = strings.TrimSpace(scene)
	folderPrefix = strings.TrimSpace(folderPrefix)
	if folderPrefix != "" {
		folderPrefix = NormalizeFolderPath(folderPrefix)
	}

	rows, err := s.store.List(ctx, resolvedID, resolvedPhone, scene, folderPrefix)
	if err != nil {
		return nil, err
	}

	var phoneMap map[string]iamcontract.UserSummary
	if s.users != nil && len(rows) > 0 {
		ids := make([]string, 0, len(rows))
		for _, r := range rows {
			if r.UserID != "" && r.UserPhone == "" {
				ids = append(ids, r.UserID)
			}
		}
		if len(ids) > 0 {
			phoneMap, _ = s.users.ResolveUsers(ctx, ids)
		}
	}

	out := make([]filecontract.FileRecord, 0, len(rows))
	for _, r := range rows {
		if r.UserPhone == "" && r.UserID != "" && phoneMap != nil {
			if u, ok := phoneMap[r.UserID]; ok {
				r.UserPhone = u.Phone
			}
		}
		out = append(out, s.withSignedURL(r))
	}
	return out, nil
}

func (s *Service) BuildFileTree(ctx context.Context, ownerUserID string) ([]filecontract.FileTreeNode, error) {
	files, err := s.ListFiles(ctx, ownerUserID, "", "")
	if err != nil {
		return nil, err
	}

	sceneOrder := []string{
		filecontract.SceneCanvasJSON,
		filecontract.SceneTemp30D,
		filecontract.SceneCommunity,
		filecontract.SceneInvoice,
		filecontract.SceneRelease,
		filecontract.SceneAvatar,
	}
	roots := make([]filecontract.FileTreeNode, 0, len(sceneOrder))

	for _, sc := range sceneOrder {
		folderStats := make(map[string]struct {
			count int
			bytes int64
		})
		var sceneCount int
		var sceneBytes int64
		for _, f := range files {
			if f.Scene != sc {
				continue
			}
			sceneCount++
			sceneBytes += f.SizeBytes
			fp := NormalizeFolderPath(f.FolderPath)
			if fp != "/" {
				st := folderStats[fp]
				st.count++
				st.bytes += f.SizeBytes
				folderStats[fp] = st
			}
		}

		children := make([]filecontract.FileTreeNode, 0, len(folderStats))
		for fp, st := range folderStats {
			children = append(children, filecontract.FileTreeNode{
				Key:        sc + ":" + fp,
				Title:      fp,
				Scene:      sc,
				FolderPath: fp,
				IsDir:      true,
				FileCount:  st.count,
				TotalBytes: st.bytes,
			})
		}
		sort.Slice(children, func(i, j int) bool { return children[i].FolderPath < children[j].FolderPath })

		roots = append(roots, filecontract.FileTreeNode{
			Key:        sc + ":/",
			Title:      validScenes[sc],
			Scene:      sc,
			FolderPath: "/",
			IsDir:      true,
			FileCount:  sceneCount,
			TotalBytes: sceneBytes,
			Children:   children,
		})
	}
	return roots, nil
}

func (s *Service) DeleteFile(ctx context.Context, ownerUserID string, isAdmin bool, fileID string) error {
	fid := strings.TrimSpace(fileID)
	rec, err := s.store.GetByID(ctx, fid)
	if err != nil || rec == nil {
		return errs.NotFound()
	}

	if !isAdmin {
		if rec.Scene == filecontract.SceneInvoice || rec.Scene == filecontract.SceneRelease {
			return errs.Forbidden(errs.CodeForbidden)
		}
		caller := strings.TrimSpace(ownerUserID)
		if caller == "" {
			return errs.Forbidden(errs.CodeForbidden)
		}
		owned := (rec.UserID != "" && rec.UserID == caller) || (rec.UserPhone != "" && rec.UserPhone == caller)
		if !owned && s.users != nil && rec.UserID != "" {
			if u, uErr := s.users.FindUser(ctx, caller); uErr == nil && u != nil && u.ID == rec.UserID {
				owned = true
			}
		}
		if !owned {
			return errs.Forbidden(errs.CodeForbidden)
		}
	}

	if err := s.store.Delete(ctx, fid); err != nil {
		return err
	}
	if drv, err := s.storage.For(rec.Storage); err == nil {
		_ = drv.Delete(rec.ObjectKey)
	}
	return nil
}
