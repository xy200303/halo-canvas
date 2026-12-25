package service

import (
	"context"
	"slices"
	"strings"
	"time"

	"halo-canvas/internal/shared/errs"
	"halo-canvas/internal/shared/uuidv7"
)

func builtinDictionarySeeds() ([]DictType, []DictItem) {
	now := time.Now()
	types := []DictType{
		{Code: "prompt_source_category", Name: "外部词库渠道分类", Description: "用于外部 JSON 词库订阅渠道的展示分类标签", IsBuiltin: true, IsActive: true, SortOrder: 1, UpdatedAt: now},
		{Code: "prompt_template_category", Name: "官方提示词模板分类", Description: "用于官方精选分镜与视觉提示词模板的场景分类", IsBuiltin: true, IsActive: true, SortOrder: 2, UpdatedAt: now},
		{Code: "media_modality", Name: "生成媒体模态", Description: "模型目录与提示词模板支持的生成媒体模态", IsBuiltin: true, IsActive: true, SortOrder: 3, UpdatedAt: now},
		{Code: "model_resolution", Name: "模型分辨率规格", Description: "视频与图像模型矩阵计价支持的分辨率规格", IsBuiltin: true, IsActive: true, SortOrder: 4, UpdatedAt: now},
		{Code: "provider_adapter", Name: "上游通道适配器", Description: "模型网关支持的上游商业通道协议适配器", IsBuiltin: true, IsActive: true, SortOrder: 5, UpdatedAt: now},
		{Code: "release_platform", Name: "客户端发布平台", Description: "桌面客户端安装包分发的目标操作系统平台", IsBuiltin: true, IsActive: true, SortOrder: 6, UpdatedAt: now},
	}

	items := []DictItem{
		{DictCode: "prompt_source_category", ItemValue: "社区精选", ItemLabel: "社区精选", TagColor: "blue", SortOrder: 1, IsActive: true},
		{DictCode: "prompt_source_category", ItemValue: "创意构图", ItemLabel: "创意构图", TagColor: "purple", SortOrder: 2, IsActive: true},
		{DictCode: "prompt_source_category", ItemValue: "影视分镜", ItemLabel: "影视分镜", TagColor: "geekblue", SortOrder: 3, IsActive: true},
		{DictCode: "prompt_source_category", ItemValue: "人像摄影", ItemLabel: "人像摄影", TagColor: "cyan", SortOrder: 4, IsActive: true},
		{DictCode: "prompt_source_category", ItemValue: "商业电商", ItemLabel: "商业电商", TagColor: "gold", SortOrder: 5, IsActive: true},
		{DictCode: "prompt_source_category", ItemValue: "动漫国风", ItemLabel: "动漫国风", TagColor: "magenta", SortOrder: 6, IsActive: true},

		{DictCode: "prompt_template_category", ItemValue: "影视分镜", ItemLabel: "影视分镜", TagColor: "geekblue", SortOrder: 1, IsActive: true},
		{DictCode: "prompt_template_category", ItemValue: "商业广告", ItemLabel: "商业广告", TagColor: "gold", SortOrder: 2, IsActive: true},
		{DictCode: "prompt_template_category", ItemValue: "连续短剧", ItemLabel: "连续短剧", TagColor: "purple", SortOrder: 3, IsActive: true},
		{DictCode: "prompt_template_category", ItemValue: "角色设定", ItemLabel: "角色设定", TagColor: "cyan", SortOrder: 4, IsActive: true},
		{DictCode: "prompt_template_category", ItemValue: "自然口播", ItemLabel: "自然口播", TagColor: "green", SortOrder: 5, IsActive: true},
		{DictCode: "prompt_template_category", ItemValue: "官方精选", ItemLabel: "官方精选", TagColor: "blue", SortOrder: 6, IsActive: true},

		{DictCode: "media_modality", ItemValue: "text", ItemLabel: "文本模型", TagColor: "geekblue", SortOrder: 1, IsActive: true},
		{DictCode: "media_modality", ItemValue: "image", ItemLabel: "生图模型", TagColor: "purple", SortOrder: 2, IsActive: true},
		{DictCode: "media_modality", ItemValue: "video", ItemLabel: "生视频模型", TagColor: "blue", SortOrder: 3, IsActive: true},
		{DictCode: "media_modality", ItemValue: "tts", ItemLabel: "语音合成", TagColor: "cyan", SortOrder: 4, IsActive: true},
		{DictCode: "media_modality", ItemValue: "music", ItemLabel: "音频生成", TagColor: "magenta", SortOrder: 5, IsActive: true},
		{DictCode: "media_modality", ItemValue: "asr", ItemLabel: "语音识别", TagColor: "green", SortOrder: 6, IsActive: true},

		{DictCode: "model_resolution", ItemValue: "720p", ItemLabel: "720p 高清", TagColor: "default", SortOrder: 1, IsActive: true},
		{DictCode: "model_resolution", ItemValue: "1080p", ItemLabel: "1080p 全高清", TagColor: "blue", SortOrder: 2, IsActive: true},
		{DictCode: "model_resolution", ItemValue: "2K", ItemLabel: "2K 超清", TagColor: "geekblue", SortOrder: 3, IsActive: true},
		{DictCode: "model_resolution", ItemValue: "4K", ItemLabel: "4K 影视级", TagColor: "gold", SortOrder: 4, IsActive: true},
		{DictCode: "model_resolution", ItemValue: "1024x1024", ItemLabel: "1024×1024 方形", TagColor: "default", SortOrder: 5, IsActive: true},
		{DictCode: "model_resolution", ItemValue: "1536x864", ItemLabel: "1536×864 横画幅 16:9", TagColor: "default", SortOrder: 6, IsActive: true},
		{DictCode: "model_resolution", ItemValue: "864x1536", ItemLabel: "864×1536 竖画幅 9:16", TagColor: "default", SortOrder: 7, IsActive: true},

		{DictCode: "provider_adapter", ItemValue: "openai_chat", ItemLabel: "Chat Completions 协议文本 (openai-chat-text)", TagColor: "geekblue", SortOrder: 1, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "openai_responses", ItemLabel: "Responses 协议文本 (openai-text)", TagColor: "blue", SortOrder: 2, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "anthropic_messages", ItemLabel: "Anthropic Messages 协议文本 (anthropic-text)", TagColor: "orange", SortOrder: 3, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "gemini_generate", ItemLabel: "Google Gemini 协议文本 (gemini-text)", TagColor: "cyan", SortOrder: 4, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "openai_images", ItemLabel: "OpenAI Images 协议生图/编辑 (openai-image)", TagColor: "purple", SortOrder: 5, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "gemini_image", ItemLabel: "Google Gemini 协议生图 (gemini-image)", TagColor: "cyan", SortOrder: 6, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "grok_image", ItemLabel: "xAI Grok 协议生图 (grok-image)", TagColor: "geekblue", SortOrder: 7, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "openai_chat_image", ItemLabel: "Chat Completions 协议生图 (openai-chat-image)", TagColor: "purple", SortOrder: 8, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "openai_responses_image", ItemLabel: "Responses 协议生图 (openai-responses-image)", TagColor: "blue", SortOrder: 9, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "volc_seedance", ItemLabel: "火山方舟 Seedance 协议视频 (seedance-video)", TagColor: "blue", SortOrder: 10, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "aliyun_wan_video", ItemLabel: "阿里百炼万相 Wan 协议视频 (wan-video)", TagColor: "gold", SortOrder: 11, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "kling_video", ItemLabel: "快手可灵 Kling 协议视频 (kling-video)", TagColor: "purple", SortOrder: 12, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "vidu_video", ItemLabel: "生数 Vidu 协议视频 (vidu-video)", TagColor: "purple", SortOrder: 13, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "minimax_hailuo_video", ItemLabel: "MiniMax 海螺协议视频 (hailuo-video)", TagColor: "magenta", SortOrder: 14, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "gemini_veo_video", ItemLabel: "Google Veo 协议视频 (gemini-video)", TagColor: "cyan", SortOrder: 15, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "openai_sora_video", ItemLabel: "OpenAI Videos 协议视频 (openai-video)", TagColor: "geekblue", SortOrder: 16, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "openai_multimodal_video", ItemLabel: "OpenAI Videos 多模态扩展协议 (openai-multimodal-video)", TagColor: "blue", SortOrder: 17, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "grok_video", ItemLabel: "xAI Grok 协议视频 (grok-video-generations)", TagColor: "geekblue", SortOrder: 18, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "grok2api_video", ItemLabel: "Grok2API 协议视频 (grok2api-video)", TagColor: "geekblue", SortOrder: 19, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "openai_speech", ItemLabel: "OpenAI Speech 协议音频 (openai-audio)", TagColor: "cyan", SortOrder: 20, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "openai_chat_audio", ItemLabel: "Chat Completions 协议音频 (openai-chat-audio)", TagColor: "magenta", SortOrder: 21, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "openai_transcriptions", ItemLabel: "OpenAI Transcriptions 语音识别协议", TagColor: "green", SortOrder: 22, IsActive: true},

		{DictCode: "release_platform", ItemValue: "win32", ItemLabel: "Windows x64 (win32)", TagColor: "blue", SortOrder: 1, IsActive: true},
		{DictCode: "release_platform", ItemValue: "darwin", ItemLabel: "macOS Apple Silicon / Intel (darwin)", TagColor: "geekblue", SortOrder: 2, IsActive: true},
		{DictCode: "release_platform", ItemValue: "linux", ItemLabel: "Linux x64 (linux)", TagColor: "default", SortOrder: 3, IsActive: true},
	}
	return types, items
}

func (s *Service) seedBaselineDictionaries(ctx context.Context) {
	if s.store == nil {
		return
	}
	types, items := builtinDictionarySeeds()
	existingTypes, _ := s.store.ListDictTypes(ctx)
	haveType := make(map[string]bool, len(existingTypes))
	for _, dt := range existingTypes {
		haveType[dt.Code] = true
	}
	for _, dt := range types {
		if !haveType[dt.Code] {
			dt.ID = uuidv7.New()
			_ = s.store.SaveDictType(ctx, dt)
		}
	}

	itemsByCode := make(map[string][]DictItem)
	for _, it := range items {
		itemsByCode[it.DictCode] = append(itemsByCode[it.DictCode], it)
	}
	for code, seedList := range itemsByCode {
		curItems, _ := s.store.ListDictItems(ctx, code, false)
		if len(curItems) == 0 && s.store.ClaimSeedOnce(ctx, "dict_items:"+code) {
			now := time.Now()
			for _, it := range seedList {
				it.ID = uuidv7.New()
				it.UpdatedAt = now
				_ = s.store.SaveDictItem(ctx, it)
			}
		}
	}
}

func (s *Service) ListDictTypes(ctx context.Context) ([]DictType, error) {
	if s.store == nil {
		return []DictType{}, nil
	}
	list, err := s.store.ListDictTypes(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(list, func(a, b DictType) int {
		if a.SortOrder != b.SortOrder {
			return a.SortOrder - b.SortOrder
		}
		return strings.Compare(a.Code, b.Code)
	})
	return list, nil
}

func (s *Service) UpsertDictType(ctx context.Context, in DictType) (DictType, error) {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	if in.Code == "" || in.Name == "" || s.store == nil {
		return DictType{}, errs.BadRequest()
	}

	existing, _ := s.store.GetDictType(ctx, in.Code)
	if existing != nil {
		in.ID = existing.ID
		in.IsBuiltin = existing.IsBuiltin
		if in.SortOrder == 0 && existing.SortOrder != 0 {
			in.SortOrder = existing.SortOrder
		}
	} else {
		if !uuidv7.IsValid(in.ID) {
			in.ID = uuidv7.New()
		}
		if in.SortOrder == 0 {
			all, _ := s.store.ListDictTypes(ctx)
			in.SortOrder = len(all) + 1
		}
	}
	in.UpdatedAt = time.Now()
	if err := s.store.SaveDictType(ctx, in); err != nil {
		return DictType{}, err
	}
	items, _ := s.store.ListDictItems(ctx, in.Code, false)
	in.ItemCount = len(items)
	return in, nil
}

func (s *Service) DeleteDictType(ctx context.Context, code string) error {
	code = strings.TrimSpace(code)
	if s.store == nil {
		return errs.NotFound()
	}
	existing, err := s.store.GetDictType(ctx, code)
	if err != nil || existing == nil {
		return errs.NotFound()
	}
	if existing.IsBuiltin {
		return errs.Forbidden(errs.CodeBuiltinDictProtected)
	}
	return s.store.DeleteDictType(ctx, code)
}

func (s *Service) ListDictItems(ctx context.Context, dictCode string, activeOnly bool) ([]DictItem, error) {
	if s.store == nil {
		return []DictItem{}, nil
	}
	list, err := s.store.ListDictItems(ctx, strings.TrimSpace(dictCode), activeOnly)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(list, func(a, b DictItem) int {
		if a.SortOrder != b.SortOrder {
			return a.SortOrder - b.SortOrder
		}
		return strings.Compare(a.ItemValue, b.ItemValue)
	})
	return list, nil
}

func (s *Service) GetActiveDictOptionsMap(ctx context.Context) map[string][]DictItem {
	types, err := s.ListDictTypes(ctx)
	if err != nil {
		return map[string][]DictItem{}
	}
	res := make(map[string][]DictItem, len(types))
	for _, dt := range types {
		if !dt.IsActive {
			continue
		}
		items, _ := s.ListDictItems(ctx, dt.Code, true)
		res[dt.Code] = items
	}
	return res
}

func (s *Service) UpsertDictItem(ctx context.Context, in DictItem) (DictItem, error) {
	in.DictCode = strings.TrimSpace(in.DictCode)
	in.ItemValue = strings.TrimSpace(in.ItemValue)
	in.ItemLabel = strings.TrimSpace(in.ItemLabel)
	if in.DictCode == "" || in.ItemValue == "" || in.ItemLabel == "" || s.store == nil {
		return DictItem{}, errs.BadRequest()
	}
	if dt, err := s.store.GetDictType(ctx, in.DictCode); err != nil || dt == nil {
		return DictItem{}, errs.NotFound()
	}

	existingList, _ := s.store.ListDictItems(ctx, in.DictCode, false)
	for _, cur := range existingList {
		if (in.ID != "" && cur.ID == in.ID) || cur.ItemValue == in.ItemValue {
			in.ID = cur.ID
			if in.SortOrder == 0 && cur.SortOrder != 0 {
				in.SortOrder = cur.SortOrder
			}
			break
		}
	}
	if !uuidv7.IsValid(in.ID) {
		in.ID = uuidv7.New()
	}
	if in.SortOrder == 0 {
		in.SortOrder = len(existingList) + 1
	}
	in.UpdatedAt = time.Now()
	if err := s.store.SaveDictItem(ctx, in); err != nil {
		return DictItem{}, err
	}
	return in, nil
}

func (s *Service) DeleteDictItem(ctx context.Context, dictCode, itemID string) error {
	if s.store == nil {
		return errs.NotFound()
	}
	return s.store.DeleteDictItem(ctx, strings.TrimSpace(dictCode), strings.TrimSpace(itemID))
}
