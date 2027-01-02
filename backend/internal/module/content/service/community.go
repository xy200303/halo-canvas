package service

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/uuidv7"
)

const (
	officialSeedAuthorID = "01940000-0000-7000-8000-000000000011"
	shareCodeAlphabet    = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
)

func generateShareCode() string {
	var buf [6]byte
	_, _ = rand.Read(buf[:])
	var b strings.Builder
	b.WriteString("HC-")
	for _, v := range buf {
		b.WriteByte(shareCodeAlphabet[int(v)%len(shareCodeAlphabet)])
	}
	return b.String()
}

func maskAuthorDisplayName(phoneOrID, rawName string) string {
	trimmed := strings.TrimSpace(rawName)
	if trimmed != "" {
		return trimmed
	}
	p := strings.TrimSpace(phoneOrID)
	if len(p) >= 4 {
		return "创作者 " + p[len(p)-4:]
	}
	return "创作者"
}

var sensitiveMetadataKeys = map[string]bool{
	"apikey":        true,
	"api_key":       true,
	"authorization": true,
	"token":         true,
	"access_token":  true,
	"secret":        true,
	"secret_key":    true,
}

func isLocalOrEphemeralString(val string) bool {
	trimmed := strings.TrimSpace(val)
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "blob:") ||
		strings.HasPrefix(lower, "data:") ||
		strings.HasPrefix(lower, "file://") ||
		strings.HasPrefix(lower, "/users/") ||
		strings.HasPrefix(lower, "/home/") {
		return true
	}
	if len(trimmed) >= 3 && trimmed[1] == ':' && (trimmed[2] == '\\' || trimmed[2] == '/') {
		return true
	}
	return false
}

func sanitizeArbitraryJSON(v any) any {
	switch val := v.(type) {
	case map[string]any:
		clean := make(map[string]any, len(val))
		for k, item := range val {
			lk := strings.ToLower(strings.TrimSpace(k))
			if sensitiveMetadataKeys[lk] || lk == "tasks" || lk == "webvideotask" || lk == "webvideosubmissionid" || lk == "storagekey" {
				continue
			}
			if lk == "status" {
				if s, ok := item.(string); ok && s == "loading" {
					clean[k] = "idle"
					continue
				}
			}
			clean[k] = sanitizeArbitraryJSON(item)
		}
		return clean
	case []any:
		out := make([]any, 0, len(val))
		for _, item := range val {
			out = append(out, sanitizeArbitraryJSON(item))
		}
		return out
	case string:
		if isLocalOrEphemeralString(val) {
			return ""
		}
		return val
	default:
		return val
	}
}

func cleanModelDisplayLabel(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if idx := strings.LastIndex(trimmed, "::"); idx >= 0 && idx+2 < len(trimmed) {
		trimmed = trimmed[idx+2:]
	}
	if idx := strings.LastIndex(trimmed, "/"); idx >= 0 && idx+1 < len(trimmed) {
		trimmed = trimmed[idx+1:]
	}
	return trimmed
}

type parsedSnapshotSummary struct {
	sanitized       json.RawMessage
	nodeCount       int
	connectionCount int
	modelsUsed      []string
	previewNodes    []CommunityPreviewNode
	previewEdges    []CommunityPreviewEdge
}

func SanitizeAndSummarizeSnapshot(raw json.RawMessage, title string) (
	sanitized json.RawMessage,
	nodeCount int,
	connectionCount int,
	modelsUsed []string,
	previewNodes []CommunityPreviewNode,
	previewEdges []CommunityPreviewEdge,
	err error,
) {
	res, pErr := sanitizeAndSummarizeSnapshot(raw, title)
	if pErr != nil {
		return nil, 0, 0, nil, nil, nil, pErr
	}
	return res.sanitized, res.nodeCount, res.connectionCount, res.modelsUsed, res.previewNodes, res.previewEdges, nil
}

func sanitizeAndSummarizeSnapshot(raw json.RawMessage, title string) (parsedSnapshotSummary, error) {
	var doc map[string]any
	if len(raw) == 0 || string(raw) == "null" {
		return parsedSnapshotSummary{}, errs.BadRequest()
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return parsedSnapshotSummary{}, errs.BadRequest()
	}

	rawNodes, _ := doc["nodes"].([]any)
	rawConns, _ := doc["connections"].([]any)

	cleanNodes := make([]any, 0, len(rawNodes))
	previewNodes := make([]CommunityPreviewNode, 0, min(16, len(rawNodes)))
	modelSet := make(map[string]bool)
	modelsUsed := make([]string, 0, 4)

	for _, item := range rawNodes {
		nodeMap, ok := item.(map[string]any)
		if !ok {
			continue
		}
		sanitizedNode, _ := sanitizeArbitraryJSON(nodeMap).(map[string]any)
		cleanNodes = append(cleanNodes, sanitizedNode)

		id, _ := sanitizedNode["id"].(string)
		nType, _ := sanitizedNode["type"].(string)
		nTitle, _ := sanitizedNode["title"].(string)
		width := asFloat(sanitizedNode["width"], 280)
		height := asFloat(sanitizedNode["height"], 200)
		var posX, posY float64
		if pos, ok := sanitizedNode["position"].(map[string]any); ok {
			posX = asFloat(pos["x"], 0)
			posY = asFloat(pos["y"], 0)
		}
		if len(previewNodes) < 16 && id != "" {
			previewNodes = append(previewNodes, CommunityPreviewNode{
				ID:     id,
				Type:   nType,
				Title:  nTitle,
				X:      posX,
				Y:      posY,
				Width:  width,
				Height: height,
			})
		}

		if meta, ok := sanitizedNode["metadata"].(map[string]any); ok {
			if mStr, ok := meta["model"].(string); ok {
				label := cleanModelDisplayLabel(mStr)
				if label != "" && !modelSet[label] && len(modelsUsed) < 4 {
					modelSet[label] = true
					modelsUsed = append(modelsUsed, label)
				}
			}
		}
	}

	cleanConns := make([]any, 0, len(rawConns))
	previewEdges := make([]CommunityPreviewEdge, 0, min(24, len(rawConns)))
	for _, item := range rawConns {
		connMap, ok := item.(map[string]any)
		if !ok {
			continue
		}
		cid, _ := connMap["id"].(string)
		fromID, _ := connMap["fromNodeId"].(string)
		toID, _ := connMap["toNodeId"].(string)
		if fromID == "" || toID == "" {
			continue
		}
		if cid == "" {
			cid = uuidv7.New()
		}
		cleanConns = append(cleanConns, map[string]any{
			"id":         cid,
			"fromNodeId": fromID,
			"toNodeId":   toID,
		})
		if len(previewEdges) < 24 {
			previewEdges = append(previewEdges, CommunityPreviewEdge{
				FromNodeID: fromID,
				ToNodeID:   toID,
			})
		}
	}

	nowISO := time.Now().UTC().Format(time.RFC3339)
	sanitizedDoc := map[string]any{
		"id":            uuidv7.New(),
		"title":         title,
		"schemaVersion": 1,
		"createdAt":     nowISO,
		"updatedAt":     nowISO,
		"nodes":         cleanNodes,
		"connections":   cleanConns,
	}
	encoded, err := json.Marshal(sanitizedDoc)
	if err != nil {
		return parsedSnapshotSummary{}, errs.BadRequest()
	}

	return parsedSnapshotSummary{
		sanitized:       encoded,
		nodeCount:       len(cleanNodes),
		connectionCount: len(cleanConns),
		modelsUsed:      modelsUsed,
		previewNodes:    previewNodes,
		previewEdges:    previewEdges,
	}, nil
}

func asFloat(v any, fallback float64) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	default:
		return fallback
	}
}

func matchesAuthor(authorID, authorPhone, viewerID, viewerPhone string) bool {
	aid := strings.TrimSpace(authorID)
	vid := strings.TrimSpace(viewerID)
	if uuidv7.IsValid(aid) && uuidv7.IsValid(vid) {
		return aid == vid
	}
	if uuidv7.IsValid(aid) {
		return false
	}
	ap := strings.TrimSpace(authorPhone)
	vp := strings.TrimSpace(viewerPhone)
	if vid != "" && (aid == vid || (ap != "" && ap == vid)) {
		return true
	}
	if vp != "" && ((ap != "" && ap == vp) || aid == vp) {
		return true
	}
	return false
}

func validateCoverURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if strings.HasPrefix(trimmed, "/api/v1/files/") || strings.HasPrefix(trimmed, "/files/") {
		return trimmed, nil
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || strings.TrimSpace(parsed.Host) == "" {
		return "", errs.BadRequest()
	}
	return trimmed, nil
}

func formatCanvasView(item CommunityCanvas, viewerID, viewerPhone string, likedMap map[string]bool, includeSnapshot, isAdmin bool) CommunityCanvas {
	if !includeSnapshot {
		item.CanvasSnapshot = nil
	}
	item.IsMine = matchesAuthor(item.AuthorID, item.AuthorPhone, viewerID, viewerPhone)
	if !isAdmin {
		item.AuthorPhone = ""
		item.AuthorID = ""
	}
	if likedMap != nil {
		item.LikedByMe = likedMap[item.ID]
	}
	if item.ModelsUsed == nil {
		item.ModelsUsed = []string{}
	}
	if item.PreviewNodes == nil {
		item.PreviewNodes = []CommunityPreviewNode{}
	}
	if item.PreviewEdges == nil {
		item.PreviewEdges = []CommunityPreviewEdge{}
	}
	return item
}

func (s *Service) resolveActorProfile(ctx context.Context, userID, userPhone, displayName string) (resolvedID, resolvedPhone, resolvedName string) {
	resolvedID = strings.TrimSpace(userID)
	resolvedPhone = strings.TrimSpace(userPhone)
	resolvedName = strings.TrimSpace(displayName)
	if s.users != nil {
		lookup := resolvedID
		if lookup == "" {
			lookup = resolvedPhone
		}
		if lookup != "" {
			if u, err := s.users.FindUser(ctx, lookup); err == nil && u != nil {
				resolvedID = u.ID
				resolvedPhone = u.Phone
				if resolvedName == "" {
					resolvedName = strings.TrimSpace(u.Nickname)
				}
			}
		}
	}
	if resolvedID == "" && resolvedPhone != "" {
		resolvedID = resolvedPhone
	}
	labelSeed := resolvedPhone
	if labelSeed == "" {
		labelSeed = resolvedID
	}
	resolvedName = maskAuthorDisplayName(labelSeed, resolvedName)
	return resolvedID, resolvedPhone, resolvedName
}

func (s *Service) ListCommunityCanvases(ctx context.Context, filter CommunityListFilter) ([]CommunityCanvas, error) {
	if s.store == nil {
		return []CommunityCanvas{}, nil
	}
	all, err := s.store.ListCommunityCanvases(ctx)
	if err != nil {
		return nil, err
	}

	viewerKey := strings.TrimSpace(filter.ViewerID)
	if viewerKey == "" {
		viewerKey = strings.TrimSpace(filter.ViewerPhone)
	}
	var likedMap map[string]bool
	if viewerKey != "" {
		likedMap, _ = s.store.ListLikedCanvasIDs(ctx, viewerKey)
	}

	sortMode := strings.ToLower(strings.TrimSpace(filter.Sort))
	if sortMode == "" {
		sortMode = "featured"
	}
	cat := strings.TrimSpace(filter.Category)
	if cat == "全部" || strings.EqualFold(cat, "all") {
		cat = ""
	}
	kw := strings.ToLower(strings.TrimSpace(filter.Keyword))

	out := make([]CommunityCanvas, 0, len(all))
	for _, item := range all {
		if !filter.AdminView {
			if sortMode == "mine" {
				if !matchesAuthor(item.AuthorID, item.AuthorPhone, filter.ViewerID, filter.ViewerPhone) {
					continue
				}
			} else {
				if item.Status != "published" || item.Visibility != "public" {
					continue
				}
			}
		} else if filter.StatusOnly != "" && item.Status != filter.StatusOnly {
			continue
		}

		if cat != "" && item.Category != cat {
			continue
		}
		if kw != "" {
			hay := strings.ToLower(item.Title + " " + item.Summary + " " + item.AuthorName + " " + item.ShareCode + " " + item.Category)
			if !strings.Contains(hay, kw) {
				continue
			}
		}
		out = append(out, formatCanvasView(item, filter.ViewerID, filter.ViewerPhone, likedMap, false, filter.AdminView))
	}

	sort.SliceStable(out, func(i, j int) bool {
		switch sortMode {
		case "latest", "mine":
			return out[i].CreatedAt.After(out[j].CreatedAt)
		case "popular":
			scoreI := out[i].LikeCount*2 + out[i].RemixCount*3 + out[i].CommentCount
			scoreJ := out[j].LikeCount*2 + out[j].RemixCount*3 + out[j].CommentCount
			if scoreI != scoreJ {
				return scoreI > scoreJ
			}
			return out[i].CreatedAt.After(out[j].CreatedAt)
		default:
			if out[i].IsFeatured != out[j].IsFeatured {
				return out[i].IsFeatured
			}
			scoreI := out[i].LikeCount + out[i].RemixCount*2
			scoreJ := out[j].LikeCount + out[j].RemixCount*2
			if scoreI != scoreJ {
				return scoreI > scoreJ
			}
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
	})
	return out, nil
}

func (s *Service) GetCommunityCanvas(ctx context.Context, idOrShareCode, viewerID, viewerPhone string, isAdmin bool) (*CommunityCanvas, error) {
	if s.store == nil {
		return nil, errs.New(errs.CodeCommunityShareNotFound, http.StatusNotFound, nil)
	}
	found, err := s.store.FindCommunityCanvas(ctx, idOrShareCode)
	if err != nil || found == nil {
		return nil, errs.New(errs.CodeCommunityShareNotFound, http.StatusNotFound, nil)
	}
	if !isAdmin && found.Status != "published" && !matchesAuthor(found.AuthorID, found.AuthorPhone, viewerID, viewerPhone) {
		return nil, errs.New(errs.CodeCommunityShareNotFound, http.StatusNotFound, nil)
	}
	viewerKey := strings.TrimSpace(viewerID)
	if viewerKey == "" {
		viewerKey = strings.TrimSpace(viewerPhone)
	}
	var likedMap map[string]bool
	if viewerKey != "" {
		likedMap, _ = s.store.ListLikedCanvasIDs(ctx, viewerKey)
	}
	cp := formatCanvasView(*found, viewerID, viewerPhone, likedMap, true, isAdmin)
	return &cp, nil
}

func (s *Service) PublishCommunityCanvas(ctx context.Context, authorID, authorPhone, authorName string, in PublishCommunityCanvasInput) (*CommunityCanvas, error) {
	resolvedID, resolvedPhone, displayAuthor := s.resolveActorProfile(ctx, authorID, authorPhone, authorName)
	if resolvedID == "" || s.store == nil {
		return nil, errs.Unauthorized()
	}

	title := strings.TrimSpace(in.Title)
	summary := strings.TrimSpace(in.Summary)
	if title == "" || utf8.RuneCountInString(title) > 80 || utf8.RuneCountInString(summary) > 600 {
		return nil, errs.BadRequest()
	}
	if err := s.CheckModeration(ctx, resolvedID, resolvedPhone, title+"\n"+summary); err != nil {
		return nil, err
	}

	parsed, err := sanitizeAndSummarizeSnapshot(in.CanvasSnapshot, title)
	if err != nil {
		return nil, err
	}

	category := strings.TrimSpace(in.Category)
	if category == "" {
		category = "电商广告"
	}
	ratio := strings.TrimSpace(in.AspectRatio)
	if ratio != "16:9" && ratio != "1:1" && ratio != "9:16" {
		ratio = "9:16"
	}
	visibility := strings.ToLower(strings.TrimSpace(in.Visibility))
	if visibility != "unlisted" {
		visibility = "public"
	}
	coverURL, err := validateCoverURL(in.CoverURL)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	srcProjID := strings.TrimSpace(in.SourceProjectID)

	if srcProjID != "" {
		if existing, fErr := s.store.FindCommunityCanvasBySource(ctx, resolvedID, resolvedPhone, srcProjID); fErr == nil && existing != nil {
			if existing.Status == "hidden" {
				return nil, errs.Forbidden(errs.CodeForbidden)
			}
			existing.AuthorID = resolvedID
			existing.AuthorPhone = resolvedPhone
			existing.AuthorName = displayAuthor
			existing.Title = title
			existing.Summary = summary
			existing.Category = category
			existing.AspectRatio = ratio
			if coverURL != "" {
				existing.CoverURL = coverURL
			}
			existing.NodeCount = parsed.nodeCount
			existing.ConnectionCount = parsed.connectionCount
			existing.ModelsUsed = parsed.modelsUsed
			existing.PreviewNodes = parsed.previewNodes
			existing.PreviewEdges = parsed.previewEdges
			existing.CanvasSnapshot = parsed.sanitized
			existing.Visibility = visibility
			existing.Status = "published"
			existing.UpdatedAt = now
			if err := s.store.SaveCommunityCanvas(ctx, *existing); err != nil {
				return nil, err
			}
			cp := formatCanvasView(*existing, resolvedID, resolvedPhone, nil, true, false)
			return &cp, nil
		}
	}

	code := generateShareCode()
	for i := 0; i < 8; i++ {
		if dup, _ := s.store.FindCommunityCanvas(ctx, code); dup == nil {
			break
		}
		code = generateShareCode()
	}

	created := CommunityCanvas{
		ID:              uuidv7.New(),
		ShareCode:       code,
		SourceProjectID: srcProjID,
		AuthorID:        resolvedID,
		AuthorPhone:     resolvedPhone,
		AuthorName:      displayAuthor,
		IsOfficial:      false,
		Title:           title,
		Summary:         summary,
		Category:        category,
		AspectRatio:     ratio,
		CoverURL:        coverURL,
		NodeCount:       parsed.nodeCount,
		ConnectionCount: parsed.connectionCount,
		ModelsUsed:      parsed.modelsUsed,
		PreviewNodes:    parsed.previewNodes,
		PreviewEdges:    parsed.previewEdges,
		CanvasSnapshot:  parsed.sanitized,
		Visibility:      visibility,
		Status:          "published",
		IsFeatured:      false,
		LikeCount:       0,
		CommentCount:    0,
		RemixCount:      0,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := s.store.SaveCommunityCanvas(ctx, created); err != nil {
		return nil, err
	}
	cp := formatCanvasView(created, resolvedID, resolvedPhone, nil, true, false)
	return &cp, nil
}

func (s *Service) DeleteCommunityCanvas(ctx context.Context, id, actorID, actorPhone string, isAdmin bool) error {
	if s.store == nil {
		return errs.New(errs.CodeCommunityShareNotFound, http.StatusNotFound, nil)
	}
	found, err := s.store.FindCommunityCanvas(ctx, id)
	if err != nil || found == nil {
		return errs.New(errs.CodeCommunityShareNotFound, http.StatusNotFound, nil)
	}
	if !isAdmin && !matchesAuthor(found.AuthorID, found.AuthorPhone, actorID, actorPhone) {
		return errs.Forbidden(errs.CodeForbidden)
	}
	return s.store.DeleteCommunityCanvas(ctx, found.ID)
}

func (s *Service) AdminModerateCommunityCanvas(ctx context.Context, id string, isFeatured *bool, status *string) (*CommunityCanvas, error) {
	if s.store == nil {
		return nil, errs.New(errs.CodeCommunityShareNotFound, http.StatusNotFound, nil)
	}
	found, err := s.store.FindCommunityCanvas(ctx, id)
	if err != nil || found == nil {
		return nil, errs.New(errs.CodeCommunityShareNotFound, http.StatusNotFound, nil)
	}
	if isFeatured != nil {
		found.IsFeatured = *isFeatured
	}
	if status != nil {
		st := strings.ToLower(strings.TrimSpace(*status))
		if st == "published" || st == "hidden" {
			found.Status = st
		}
	}
	found.UpdatedAt = time.Now()
	if err := s.store.SaveCommunityCanvas(ctx, *found); err != nil {
		return nil, err
	}
	cp := formatCanvasView(*found, "", "", nil, false, true)
	return &cp, nil
}

func (s *Service) ToggleCommunityLike(ctx context.Context, id, userID, userPhone string) (bool, int, error) {
	userKey := strings.TrimSpace(userID)
	if userKey == "" {
		userKey = strings.TrimSpace(userPhone)
	}
	if userKey == "" || s.store == nil {
		return false, 0, errs.Unauthorized()
	}
	found, err := s.store.FindCommunityCanvas(ctx, id)
	if err != nil || found == nil || found.Status != "published" {
		return false, 0, errs.New(errs.CodeCommunityShareNotFound, http.StatusNotFound, nil)
	}
	return s.store.ToggleCommunityLike(ctx, found.ID, userKey)
}

func (s *Service) RecordCommunityRemix(ctx context.Context, idOrShareCode, viewerID, viewerPhone string) (*CommunityCanvas, error) {
	if s.store == nil {
		return nil, errs.New(errs.CodeCommunityShareNotFound, http.StatusNotFound, nil)
	}
	found, err := s.store.FindCommunityCanvas(ctx, idOrShareCode)
	if err != nil || found == nil || (found.Status != "published" && !matchesAuthor(found.AuthorID, found.AuthorPhone, viewerID, viewerPhone)) {
		return nil, errs.New(errs.CodeCommunityShareNotFound, http.StatusNotFound, nil)
	}
	newCount, err := s.store.IncrementCommunityRemix(ctx, found.ID)
	if err != nil {
		return nil, err
	}
	found.RemixCount = newCount
	viewerKey := strings.TrimSpace(viewerID)
	if viewerKey == "" {
		viewerKey = strings.TrimSpace(viewerPhone)
	}
	var likedMap map[string]bool
	if viewerKey != "" {
		likedMap, _ = s.store.ListLikedCanvasIDs(ctx, viewerKey)
	}
	cp := formatCanvasView(*found, viewerID, viewerPhone, likedMap, true, false)
	return &cp, nil
}

func (s *Service) ListCommunityComments(ctx context.Context, canvasID, viewerID, viewerPhone string, isAdmin bool) ([]CommunityComment, error) {
	if s.store == nil {
		return nil, errs.New(errs.CodeCommunityShareNotFound, http.StatusNotFound, nil)
	}
	found, err := s.store.FindCommunityCanvas(ctx, canvasID)
	if err != nil || found == nil || (!isAdmin && found.Status != "published" && !matchesAuthor(found.AuthorID, found.AuthorPhone, viewerID, viewerPhone)) {
		return nil, errs.New(errs.CodeCommunityShareNotFound, http.StatusNotFound, nil)
	}
	list, err := s.store.ListCommunityComments(ctx, found.ID)
	if err != nil {
		return nil, err
	}
	canvasMine := matchesAuthor(found.AuthorID, found.AuthorPhone, viewerID, viewerPhone)
	out := make([]CommunityComment, 0, len(list))
	for _, cm := range list {
		commentMine := matchesAuthor(cm.AuthorID, cm.AuthorPhone, viewerID, viewerPhone)
		cm.CanDelete = isAdmin || canvasMine || commentMine
		if !isAdmin {
			cm.AuthorID = ""
			cm.AuthorPhone = ""
		}
		out = append(out, cm)
	}
	return out, nil
}

func (s *Service) AddCommunityComment(ctx context.Context, canvasID, authorID, authorPhone, authorName, contentText, parentID string) (*CommunityComment, error) {
	resolvedID, resolvedPhone, displayAuthor := s.resolveActorProfile(ctx, authorID, authorPhone, authorName)
	if resolvedID == "" || s.store == nil {
		return nil, errs.Unauthorized()
	}
	body := strings.TrimSpace(contentText)
	if body == "" || utf8.RuneCountInString(body) > 500 {
		return nil, errs.New(errs.CodeCommunityCommentEmpty, http.StatusBadRequest, nil)
	}
	if err := s.CheckModeration(ctx, resolvedID, resolvedPhone, body); err != nil {
		return nil, err
	}

	found, err := s.store.FindCommunityCanvas(ctx, canvasID)
	if err != nil || found == nil || found.Status != "published" {
		return nil, errs.New(errs.CodeCommunityShareNotFound, http.StatusNotFound, nil)
	}

	comment := CommunityComment{
		ID:          uuidv7.New(),
		CanvasID:    found.ID,
		AuthorID:    resolvedID,
		AuthorPhone: resolvedPhone,
		AuthorName:  displayAuthor,
		Content:     body,
		ParentID:    strings.TrimSpace(parentID),
		CanDelete:   true,
		CreatedAt:   time.Now(),
	}
	if err := s.store.AddCommunityComment(ctx, comment); err != nil {
		return nil, err
	}
	cp := comment
	cp.AuthorID = ""
	cp.AuthorPhone = ""
	return &cp, nil
}

func (s *Service) DeleteCommunityComment(ctx context.Context, canvasID, commentID, actorID, actorPhone string, isAdmin bool) error {
	if s.store == nil {
		return errs.New(errs.CodeCommunityShareNotFound, http.StatusNotFound, nil)
	}
	found, err := s.store.FindCommunityCanvas(ctx, canvasID)
	if err != nil || found == nil {
		return errs.New(errs.CodeCommunityShareNotFound, http.StatusNotFound, nil)
	}
	list, err := s.store.ListCommunityComments(ctx, found.ID)
	if err != nil {
		return err
	}
	var target *CommunityComment
	for i := range list {
		if list[i].ID == strings.TrimSpace(commentID) {
			target = &list[i]
			break
		}
	}
	if target == nil {
		return errs.NotFound()
	}
	canvasMine := matchesAuthor(found.AuthorID, found.AuthorPhone, actorID, actorPhone)
	commentMine := matchesAuthor(target.AuthorID, target.AuthorPhone, actorID, actorPhone)
	if !isAdmin && !canvasMine && !commentMine {
		return errs.Forbidden(errs.CodeForbidden)
	}
	_, err = s.store.DeleteCommunityComment(ctx, found.ID, target.ID)
	return err
}

type seedCanvasRecipe struct {
	shareCode  string
	authorName string
	title      string
	summary    string
	category   string
	ratio      string
	featured   bool
	likes      int
	remixes    int
	models     []string
	nodes      []map[string]any
	edges      [][2]string
	comments   [][2]string
}

func buildCommunitySeeds(now time.Time) ([]CommunityCanvas, []CommunityComment) {
	recipes := []seedCanvasRecipe{
		{
			shareCode:  "HC-TEA916",
			authorName: "林导 · 商业TVC",
			title:      "国风冷萃茶 15s 微距光影短片",
			summary:    "以冻顶乌龙茶瓶作为唯一商品一致性锚点，扇出冰块撞击、琥珀茶汤晕染与竹影晨光落版 3 组首帧与动态推镜，替换首张白底商品图即可复刻整套饮品广告。",
			category:   "电商广告",
			ratio:      "9:16",
			featured:   true,
			likes:      128,
			remixes:    46,
			models:     []string{"flux-kontext-pro", "seedance-1.5-lite", "minimax-speech-02"},
			nodes: []map[string]any{
				{"id": "script-1", "type": "text", "title": "15s 饮品微距分镜脚本", "x": 80, "y": 140, "w": 300, "h": 220, "content": "镜1：冰块坠入磨砂瓶微距飞溅；镜2：琥珀茶汤慢动作晕染；镜3：竹帘晨光呼吸推镜落版。"},
				{"id": "anchor-1", "type": "image", "title": "商品一致性锚点 · 冷萃茶瓶", "x": 450, "y": 240, "w": 280, "h": 340, "prompt": "Frosted glass cold-brew oolong tea bottle, clean studio warm stone backdrop, crisp label typography, product consistency anchor"},
				{"id": "kf-1", "type": "image", "title": "分镜1首帧 · 冰块微距撞击", "x": 820, "y": 60, "w": 260, "h": 320, "prompt": "High-speed macro shot, crystal ice cubes splashing around the frosted tea bottle, suspended water droplets, rim lighting"},
				{"id": "kf-2", "type": "image", "title": "分镜2首帧 · 琥珀茶汤晕染", "x": 820, "y": 420, "w": 260, "h": 320, "prompt": "Extreme macro golden oolong tea swirling inside clear ice water, warm refractive caustics"},
				{"id": "vid-1", "type": "video", "title": "分镜1动态 · 60fps 高速推镜", "x": 1160, "y": 60, "w": 300, "h": 260, "prompt": "Slow-motion 60fps dolly-in as condensation droplets glide down the bottle"},
				{"id": "vid-2", "type": "video", "title": "分镜2动态 · 茶汤流体环绕", "x": 1160, "y": 380, "w": 300, "h": 260, "prompt": "Smooth orbital macro camera following golden tea clouds diffusing around ice"},
				{"id": "vo-1", "type": "audio", "title": "旁白配音 · 清润女声口播", "x": 1160, "y": 680, "w": 300, "h": 150, "prompt": "零糖冷萃，把整片春山清晨的回甘，锁进这一口冰凉。"},
			},
			edges: [][2]string{
				{"script-1", "anchor-1"}, {"anchor-1", "kf-1"}, {"anchor-1", "kf-2"}, {"kf-1", "vid-1"}, {"kf-2", "vid-2"},
			},
			comments: [][2]string{
				{"陈制片", "把冷萃茶锚点换成我们新品气泡水白底图，3 个镜头的瓶身折射依然稳稳对齐，省了一下午调词时间。"},
				{"阿泽视觉", "第二镜琥珀茶汤的焦散光词写得很准，配合 Seedance 5 秒慢推质感很干净。"},
			},
		},
		{
			shareCode:  "HC-CYB204",
			authorName: "陆川 · 漫剧工坊",
			title:      "赛博雨夜双机位正反打对峙",
			summary:    "先固定银发女主与风衣侦探两张角色设定锚点，再拆出天台大全景建立镜头与冷暖反差特写正反打，适合悬疑短剧与 AI 漫剧开场黄金 10 秒。",
			category:   "短剧漫剧",
			ratio:      "16:9",
			featured:   true,
			likes:      96,
			remixes:    34,
			models:     []string{"flux-kontext-pro", "seedance-2.0-pro"},
			nodes: []map[string]any{
				{"id": "script-1", "type": "text", "title": "第一场 · 雨夜天台对峙剧本", "x": 80, "y": 200, "w": 290, "h": 220, "content": "霓虹雨夜天台，两人在全息广告牌冷光下对峙，镜头从远景压迫推进至瞳孔倒影特写。"},
				{"id": "char-a", "type": "image", "title": "角色锚点 A · 银发战术女主", "x": 430, "y": 80, "w": 280, "h": 240, "prompt": "Character turnaround sheet, silver-haired cyberpunk courier in matte white jacket, consistent facial features"},
				{"id": "char-b", "type": "image", "title": "角色锚点 B · 风衣调查员", "x": 430, "y": 360, "w": 280, "h": 240, "prompt": "Character sheet, weary detective in dark trench coat, warm amber collar light, cinematic realism"},
				{"id": "shot-1", "type": "image", "title": "镜1首帧 · 天台雨夜大全景", "x": 790, "y": 60, "w": 320, "h": 210, "prompt": "Wide anamorphic establishing shot on rainy rooftop, two figures facing each other, wet asphalt reflections"},
				{"id": "shot-2", "type": "image", "title": "镜2首帧 · 女主回眸过肩近景", "x": 790, "y": 310, "w": 320, "h": 210, "prompt": "Over-the-shoulder close-up of silver-haired woman turning slightly in rain, cyan rim light"},
				{"id": "vid-1", "type": "video", "title": "镜1运镜 · 低机位缓推", "x": 1180, "y": 60, "w": 320, "h": 210, "prompt": "Slow low-angle crane push-in through falling rain and volumetric steam"},
				{"id": "vid-2", "type": "video", "title": "镜2运镜 · 呼吸微表情定格", "x": 1180, "y": 310, "w": 320, "h": 210, "prompt": "Subtle hair movement in wind, shallow depth of field rack focus to eyes"},
			},
			edges: [][2]string{
				{"script-1", "char-a"}, {"script-1", "char-b"}, {"char-a", "shot-1"}, {"char-b", "shot-1"}, {"char-a", "shot-2"}, {"shot-1", "vid-1"}, {"shot-2", "vid-2"},
			},
			comments: [][2]string{
				{"漫剧小林", "双角色锚点同时连进全景节点的拓扑很清晰，人物服装不会串色。"},
			},
		},
		{
			shareCode:  "HC-EAR880",
			authorName: "Studio Nord",
			title:      "极简钛金属耳机工业光影展示",
			summary:    "针对 3C 数码单品的极简暗调摄影画布：包含转轴阻尼微距、耳罩声学网布纹理特写与悬浮旋转落版，适合新品首发主视频。",
			category:   "品牌视觉",
			ratio:      "16:9",
			featured:   true,
			likes:      83,
			remixes:    29,
			models:     []string{"flux-kontext-pro", "kling-v2.5-pro"},
			nodes: []map[string]any{
				{"id": "anchor", "type": "image", "title": "产品锚点 · 拉丝钛金属耳机", "x": 120, "y": 190, "w": 300, "h": 240, "prompt": "Brushed titanium over-ear headphones on dark slate pedestal, architectural side key light"},
				{"id": "detail-1", "type": "image", "title": "微距1 · CNC 转轴切角高光", "x": 500, "y": 70, "w": 300, "h": 210, "prompt": "Macro detail of CNC anodized titanium hinge, sweeping specular highlight"},
				{"id": "detail-2", "type": "image", "title": "微距2 · 声学金属编织网罩", "x": 500, "y": 330, "w": 300, "h": 210, "prompt": "Extreme close-up acoustic mesh texture, subtle warm rim glow"},
				{"id": "hero-vid", "type": "video", "title": "成片镜头 · 失重悬浮旋转落版", "x": 880, "y": 190, "w": 330, "h": 240, "prompt": "Zero-gravity slow 45-degree turntable rotation, soft light sweep across titanium arc"},
			},
			edges: [][2]string{
				{"anchor", "detail-1"}, {"anchor", "detail-2"}, {"detail-1", "hero-vid"}, {"detail-2", "hero-vid"},
			},
			comments: [][2]string{
				{"工业设计师K", "金属高光扫过的那条提示词用在手表和相机镜头上效果也极好。"},
			},
		},
		{
			shareCode:  "HC-COF520",
			authorName: "南山主理人",
			title:      "原木手冲咖啡馆主理人自然光口播",
			summary:    "纪实感知识分享/品牌故事口播画布：包含人物形象锚点、吧台冲煮 B-Roll 空镜与口播语音对轨，直接导出即可采用「配音时长主导」合成。",
			category:   "真人口播",
			ratio:      "9:16",
			featured:   false,
			likes:      64,
			remixes:    21,
			models:     []string{"flux-kontext-pro", "seedance-1.5-lite", "minimax-speech-02"},
			nodes: []map[string]any{
				{"id": "host", "type": "image", "title": "出镜人像锚点 · 咖啡主理人", "x": 100, "y": 160, "w": 260, "h": 320, "prompt": "Documentary medium portrait of barista in linen apron behind walnut pour-over bar, afternoon window light"},
				{"id": "broll", "type": "image", "title": "B-Roll 首帧 · 闷蒸水流特写", "x": 440, "y": 60, "w": 260, "h": 300, "prompt": "Close-up gooseneck kettle pouring hot water over fresh coffee grounds, rising steam in sunbeam"},
				{"id": "vid-a", "type": "video", "title": "A-Roll · 自然平视讲述镜头", "x": 800, "y": 60, "w": 280, "h": 260, "prompt": "Handheld 50mm natural talking-head shot, subtle warm nod and hand gesture"},
				{"id": "vid-b", "type": "video", "title": "B-Roll · 咖啡液滴落滤杯", "x": 800, "y": 360, "w": 280, "h": 260, "prompt": "Close-up amber coffee dripping into glass server, gentle steam"},
				{"id": "voice", "type": "audio", "title": "主理人口播干声", "x": 440, "y": 400, "w": 280, "h": 150, "prompt": "很多人问手冲怎么避开苦涩，其实关键就在前三十秒闷蒸的水温与注水高度。"},
			},
			edges: [][2]string{
				{"host", "broll"}, {"host", "vid-a"}, {"broll", "vid-b"}, {"voice", "vid-a"},
			},
			comments: nil,
		},
		{
			shareCode:  "HC-MEC303",
			authorName: "白昼概念设定",
			title:      "国潮白瓷机甲少女三视图与动态测试",
			summary:    "从世界观文字设定生成标准正/侧/背角色三视图锚点，再派生战斗姿态海报与微风发丝动态测试片，适合游戏美术提案。",
			category:   "短剧漫剧",
			ratio:      "1:1",
			featured:   false,
			likes:      71,
			remixes:    18,
			models:     []string{"deepseek-v3-storyboard", "flux-kontext-pro", "seedance-1.5-lite"},
			nodes: []map[string]any{
				{"id": "lore", "type": "text", "title": "角色世界观与材质设定", "x": 80, "y": 180, "w": 280, "h": 200, "content": "宋代汝窑天青釉色装甲与碳纤维内衬结合，克制温润的东方科幻材质。"},
				{"id": "sheet", "type": "image", "title": "三视图设定表锚点", "x": 430, "y": 150, "w": 300, "h": 280, "prompt": "Character turnaround sheet front side back view, celadon porcelain mecha armor, neutral stone background"},
				{"id": "pose", "type": "image", "title": "衍生海报 · 檐角远眺构图", "x": 810, "y": 80, "w": 280, "h": 280, "prompt": "Editorial key visual perched on misty ancient roof eave, celadon armor catching dawn light"},
				{"id": "turntable", "type": "video", "title": "衍生动态 · 待机呼吸光效", "x": 810, "y": 400, "w": 280, "h": 240, "prompt": "Subtle idle breathing animation, cape fluttering softly in morning mist"},
			},
			edges: [][2]string{
				{"lore", "sheet"}, {"sheet", "pose"}, {"pose", "turntable"},
			},
			comments: nil,
		},
		{
			shareCode:  "HC-ZEN772",
			authorName: "东方器物志",
			title:      "宋韵香器静物晨昏光影流转",
			summary:    "单件文创器物的多时段光影叙事画布：保持器物造型与釉色不变，一次性对比清晨冷雾、午后斜阳与烛火夜读三种空间氛围。",
			category:   "电商广告",
			ratio:      "16:9",
			featured:   false,
			likes:      52,
			remixes:    15,
			models:     []string{"flux-kontext-pro", "seedance-1.5-lite"},
			nodes: []map[string]any{
				{"id": "vessel", "type": "image", "title": "器物锚点 · 青釉博山香炉", "x": 100, "y": 210, "w": 290, "h": 230, "prompt": "Song dynasty celadon ceramic incense burner on aged elm table, clean reference anchor"},
				{"id": "dawn", "type": "image", "title": "氛围A · 竹窗清晓冷雾", "x": 480, "y": 40, "w": 290, "h": 190, "prompt": "Cool blue morning mist through bamboo window, thin white incense smoke rising vertically"},
				{"id": "noon", "type": "image", "title": "氛围B · 午后斜阳木纹", "x": 480, "y": 250, "w": 290, "h": 190, "prompt": "Warm afternoon sunbeam casting window lattice shadow across celadon glaze"},
				{"id": "night", "type": "video", "title": "动态成片 · 缕缕青烟慢镜头", "x": 860, "y": 150, "w": 310, "h": 230, "prompt": "Meditative macro slow-motion incense smoke curling gently in warm candlelight"},
			},
			edges: [][2]string{
				{"vessel", "dawn"}, {"vessel", "noon"}, {"noon", "night"},
			},
			comments: nil,
		},
	}

	canvases := make([]CommunityCanvas, 0, len(recipes))
	allComments := make([]CommunityComment, 0, 8)

	for idx, r := range recipes {
		createdTime := now.Add(-time.Duration(idx*5+1) * time.Hour)
		docNodes := make([]map[string]any, 0, len(r.nodes))
		previewNodes := make([]CommunityPreviewNode, 0, len(r.nodes))
		for _, n := range r.nodes {
			id := n["id"].(string)
			nType := n["type"].(string)
			nTitle := n["title"].(string)
			x := asFloat(n["x"], 0)
			y := asFloat(n["y"], 0)
			w := asFloat(n["w"], 280)
			h := asFloat(n["h"], 200)
			meta := map[string]any{"status": "idle"}
			if c, ok := n["content"].(string); ok && c != "" {
				meta["content"] = c
			}
			if p, ok := n["prompt"].(string); ok && p != "" {
				meta["prompt"] = p
				meta["composerContent"] = p
			}
			docNodes = append(docNodes, map[string]any{
				"id":       id,
				"type":     nType,
				"title":    nTitle,
				"position": map[string]any{"x": x, "y": y},
				"width":    w,
				"height":   h,
				"metadata": meta,
			})
			previewNodes = append(previewNodes, CommunityPreviewNode{
				ID:     id,
				Type:   nType,
				Title:  nTitle,
				X:      x,
				Y:      y,
				Width:  w,
				Height: h,
			})
		}

		docConns := make([]map[string]any, 0, len(r.edges))
		previewEdges := make([]CommunityPreviewEdge, 0, len(r.edges))
		for _, e := range r.edges {
			docConns = append(docConns, map[string]any{
				"id":         uuidv7.New(),
				"fromNodeId": e[0],
				"toNodeId":   e[1],
			})
			previewEdges = append(previewEdges, CommunityPreviewEdge{
				FromNodeID: e[0],
				ToNodeID:   e[1],
			})
		}

		snapBytes, _ := json.Marshal(map[string]any{
			"id":            uuidv7.New(),
			"title":         r.title,
			"schemaVersion": 1,
			"createdAt":     createdTime.UTC().Format(time.RFC3339),
			"updatedAt":     createdTime.UTC().Format(time.RFC3339),
			"nodes":         docNodes,
			"connections":   docConns,
		})

		canvasID := uuidv7.New()
		for cIdx, cm := range r.comments {
			allComments = append(allComments, CommunityComment{
				ID:         uuidv7.New(),
				CanvasID:   canvasID,
				AuthorID:   officialSeedAuthorID,
				AuthorName: cm[0],
				Content:    cm[1],
				CreatedAt:  createdTime.Add(time.Duration(cIdx+1) * 20 * time.Minute),
			})
		}

		canvases = append(canvases, CommunityCanvas{
			ID:              canvasID,
			ShareCode:       r.shareCode,
			AuthorID:        officialSeedAuthorID,
			AuthorName:      r.authorName,
			IsOfficial:      true,
			Title:           r.title,
			Summary:         r.summary,
			Category:        r.category,
			AspectRatio:     r.ratio,
			NodeCount:       len(docNodes),
			ConnectionCount: len(docConns),
			ModelsUsed:      r.models,
			PreviewNodes:    previewNodes,
			PreviewEdges:    previewEdges,
			CanvasSnapshot:  snapBytes,
			Visibility:      "public",
			Status:          "published",
			IsFeatured:      r.featured,
			LikeCount:       r.likes,
			CommentCount:    len(r.comments),
			RemixCount:      r.remixes,
			CreatedAt:       createdTime,
			UpdatedAt:       createdTime,
		})
	}
	return canvases, allComments
}
