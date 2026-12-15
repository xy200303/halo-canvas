package file

import (
	"bytes"
	"context"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/filelink"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/storage"
	"gorm.io/gorm"
)

const (
	SceneCanvasJSON = "canvas_json"
	SceneTemp30D    = "temp30d"
	SceneCommunity  = "community"
	SceneAvatar     = "avatar"
	SceneInvoice    = "invoice"
	SceneRelease    = "release"
)

var validScenes = map[string]string{
	SceneCanvasJSON: "画布拓扑快照 (/canvas_json)",
	SceneTemp30D:    "30天生成原片缓存 (/temp30d)",
	SceneCommunity:  "社区共享画布封面 (/community)",
	SceneAvatar:     "用户头像资产 (/avatar)",
	SceneInvoice:    "电子发票归档 (/invoice)",
	SceneRelease:    "客户端版本包 (/release)",
}

// FileRecord models `upload_files`: only `id` (file_id) and pure-ASCII `object_key` are persisted, never full URLs.
type FileRecord struct {
	ID          string     `json:"file_id"`
	UserPhone   string     `json:"user_phone"`
	Scene       string     `json:"scene"`
	FolderPath  string     `json:"folder_path"`
	Storage     string     `json:"storage"`
	ObjectKey   string     `json:"object_key"`
	Name        string     `json:"name"`
	ContentType string     `json:"content_type"`
	SizeBytes   int64      `json:"size_bytes"`
	SHA256Hex   string     `json:"sha256_hex"`
	SignedURL   string     `json:"signed_url"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

type FileTreeNode struct {
	Key        string         `json:"key"`
	Title      string         `json:"title"`
	Scene      string         `json:"scene"`
	FolderPath string         `json:"folder_path"`
	IsDir      bool           `json:"is_dir"`
	FileCount  int            `json:"file_count"`
	TotalBytes int64          `json:"total_bytes"`
	Children   []FileTreeNode `json:"children,omitempty"`
}

type SaveFileInput struct {
	UserPhone   string
	Scene       string
	FolderPath  string
	FileName    string
	ContentType string
	Data        []byte
	TTL         time.Duration
}

type Contract interface {
	SaveFile(ctx context.Context, in SaveFileInput) (*FileRecord, error)
	GetFileMeta(ctx context.Context, fileID string) (*FileRecord, error)
	ReadFileContent(ctx context.Context, fileID string) (*FileRecord, []byte, string, error)
	ListFiles(ctx context.Context, ownerPhone, scene, folderPrefix string) ([]FileRecord, error)
	BuildFileTree(ctx context.Context, ownerPhone string) ([]FileTreeNode, error)
	DeleteFile(ctx context.Context, ownerPhone string, isAdmin bool, fileID string) error
	SignedURL(fileID string) string
	VerifySignedAccess(fileID, exp, sig string) bool
}

type Service struct {
	mu      sync.RWMutex
	db      *gorm.DB
	storage *storage.Registry
	signer  *filelink.Signer
	files   map[string]*FileRecord // used only when s.db == nil (in-memory unit tests)
}

func NewService(reg *storage.Registry, linkSecret string) *Service {
	return &Service{
		storage: reg,
		signer:  filelink.NewSigner(linkSecret, 4*time.Hour),
		files:   make(map[string]*FileRecord),
	}
}

func normalizeScene(raw string) string {
	sc := strings.ToLower(strings.TrimSpace(raw))
	if _, ok := validScenes[sc]; ok {
		return sc
	}
	return SceneTemp30D
}

func normalizeFolderPath(raw string) string {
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

func (s *Service) withSignedURL(rec *FileRecord) FileRecord {
	cp := *rec
	cp.SignedURL = s.SignedURL(cp.ID)
	return cp
}

// SaveFile writes bytes into the active storage driver using a pure-ASCII object key while retaining UTF-8 display name.
func (s *Service) SaveFile(_ context.Context, in SaveFileInput) (*FileRecord, error) {
	if len(in.Data) == 0 {
		return nil, errs.BadRequest()
	}
	scene := normalizeScene(in.Scene)
	folder := normalizeFolderPath(in.FolderPath)
	fileID := "f_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:20]
	name := strings.TrimSpace(in.FileName)
	if name == "" {
		name = fileID + ".bin"
	}
	ct := strings.TrimSpace(in.ContentType)
	if ct == "" {
		ct = "application/octet-stream"
	}

	drv := s.storage.Default()
	objKey := storage.BuildASCIIObjectKey(scene, in.UserPhone, fileID, name)
	if err := drv.Put(objKey, ct, bytes.NewReader(in.Data)); err != nil {
		return nil, err
	}

	var expPtr *time.Time
	if in.TTL > 0 {
		exp := time.Now().Add(in.TTL)
		expPtr = &exp
	} else if scene == SceneTemp30D {
		exp := time.Now().Add(30 * 24 * time.Hour)
		expPtr = &exp
	}

	rec := &FileRecord{
		ID:          fileID,
		UserPhone:   strings.TrimSpace(in.UserPhone),
		Scene:       scene,
		FolderPath:  folder,
		Storage:     drv.Name(),
		ObjectKey:   objKey,
		Name:        name,
		ContentType: ct,
		SizeBytes:   int64(len(in.Data)),
		SHA256Hex:   storage.SHA256Hex(in.Data),
		ExpiresAt:   expPtr,
		CreatedAt:   time.Now(),
	}

	if s.db != nil {
		if err := s.persistFileRecordDB(rec); err != nil {
			_ = drv.Delete(objKey)
			return nil, err
		}
		out := s.withSignedURL(rec)
		return &out, nil
	}

	s.mu.Lock()
	s.files[fileID] = rec
	s.mu.Unlock()

	out := s.withSignedURL(rec)
	return &out, nil
}

func (s *Service) getFileRecord(fileID string) (*FileRecord, bool) {
	fid := strings.TrimSpace(fileID)
	if fid == "" {
		return nil, false
	}
	if s.db != nil {
		var row uploadFileRow
		if err := s.db.Where("id = ?", fid).First(&row).Error; err != nil {
			return nil, false
		}
		return fromUploadFileRow(row), true
	}
	s.mu.RLock()
	rec, ok := s.files[fid]
	s.mu.RUnlock()
	if !ok {
		return nil, false
	}
	cp := *rec
	return &cp, true
}

func (s *Service) GetFileMeta(_ context.Context, fileID string) (*FileRecord, error) {
	rec, ok := s.getFileRecord(fileID)
	if !ok {
		return nil, errs.NotFound()
	}
	out := s.withSignedURL(rec)
	return &out, nil
}

// ReadFileContent dispatches strictly to the `rec.Storage` driver recorded at upload time (zero cross-driver guessing).
func (s *Service) ReadFileContent(_ context.Context, fileID string) (*FileRecord, []byte, string, error) {
	rec, ok := s.getFileRecord(fileID)
	if !ok {
		return nil, nil, "", errs.NotFound()
	}
	meta := s.withSignedURL(rec)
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

func (s *Service) ListFiles(_ context.Context, ownerPhone, scene, folderPrefix string) ([]FileRecord, error) {
	ownerPhone = strings.TrimSpace(ownerPhone)
	scene = strings.TrimSpace(scene)
	folderPrefix = strings.TrimSpace(folderPrefix)
	if folderPrefix != "" {
		folderPrefix = normalizeFolderPath(folderPrefix)
	}

	if s.db != nil {
		q := s.db.Model(&uploadFileRow{}).Order("created_at DESC")
		if ownerPhone != "" {
			q = q.Where("user_phone = ?", ownerPhone)
		}
		if scene != "" {
			q = q.Where("scene = ?", scene)
		}
		if folderPrefix != "" && folderPrefix != "/" {
			q = q.Where("folder_path LIKE ?", folderPrefix+"%")
		}
		var rows []uploadFileRow
		if err := q.Find(&rows).Error; err != nil {
			return nil, err
		}
		out := make([]FileRecord, 0, len(rows))
		for _, r := range rows {
			out = append(out, s.withSignedURL(fromUploadFileRow(r)))
		}
		return out, nil
	}

	s.mu.RLock()
	out := make([]FileRecord, 0, len(s.files))
	for _, rec := range s.files {
		if ownerPhone != "" && rec.UserPhone != ownerPhone {
			continue
		}
		if scene != "" && rec.Scene != scene {
			continue
		}
		if folderPrefix != "" && folderPrefix != "/" && !strings.HasPrefix(rec.FolderPath, folderPrefix) {
			continue
		}
		out = append(out, s.withSignedURL(rec))
	}
	s.mu.RUnlock()

	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

// BuildFileTree constructs the unified hierarchical virtual directory tree grouped by scene -> nested folder_path.
func (s *Service) BuildFileTree(ctx context.Context, ownerPhone string) ([]FileTreeNode, error) {
	files, err := s.ListFiles(ctx, ownerPhone, "", "")
	if err != nil {
		return nil, err
	}

	sceneOrder := []string{SceneCanvasJSON, SceneTemp30D, SceneCommunity, SceneInvoice, SceneRelease, SceneAvatar}
	roots := make([]FileTreeNode, 0, len(sceneOrder))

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
			fp := normalizeFolderPath(f.FolderPath)
			if fp != "/" {
				st := folderStats[fp]
				st.count++
				st.bytes += f.SizeBytes
				folderStats[fp] = st
			}
		}

		children := make([]FileTreeNode, 0, len(folderStats))
		for fp, st := range folderStats {
			children = append(children, FileTreeNode{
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

		roots = append(roots, FileTreeNode{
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

func (s *Service) DeleteFile(_ context.Context, ownerPhone string, isAdmin bool, fileID string) error {
	fileID = strings.TrimSpace(fileID)
	if s.db != nil {
		var row uploadFileRow
		if err := s.db.Where("id = ?", fileID).First(&row).Error; err != nil {
			return errs.NotFound()
		}
		rec := fromUploadFileRow(row)
		if !isAdmin && rec.UserPhone != strings.TrimSpace(ownerPhone) {
			return errs.Forbidden(errs.CodeForbidden)
		}
		if err := s.db.Where("id = ?", fileID).Delete(&uploadFileRow{}).Error; err != nil {
			return err
		}
		if drv, err := s.storage.For(rec.Storage); err == nil {
			_ = drv.Delete(rec.ObjectKey)
		}
		return nil
	}

	s.mu.Lock()
	rec, ok := s.files[fileID]
	if !ok {
		s.mu.Unlock()
		return errs.NotFound()
	}
	if !isAdmin && rec.UserPhone != strings.TrimSpace(ownerPhone) {
		s.mu.Unlock()
		return errs.Forbidden(errs.CodeForbidden)
	}
	delete(s.files, fileID)
	s.mu.Unlock()

	if drv, err := s.storage.For(rec.Storage); err == nil {
		_ = drv.Delete(rec.ObjectKey)
	}
	return nil
}
