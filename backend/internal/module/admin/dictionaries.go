package admin

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/halocanvas/halo-canvas/backend/internal/pkg/errs"
)

type DictType struct {
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	IsBuiltin   bool      `json:"is_builtin"`
	IsActive    bool      `json:"is_active"`
	SortOrder   int       `json:"sort_order"`
	ItemCount   int       `json:"item_count"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type DictItem struct {
	ID        string    `json:"id"`
	DictCode  string    `json:"dict_code"`
	ItemValue string    `json:"item_value"`
	ItemLabel string    `json:"item_label"`
	TagColor  string    `json:"tag_color"`
	SortOrder int       `json:"sort_order"`
	IsActive  bool      `json:"is_active"`
	Remark    string    `json:"remark"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (s *Service) seedDefaultDictionaries() {
	now := time.Now()
	types := []DictType{
		{Code: "prompt_source_category", Name: "外部词库渠道分类", Description: "用于外部 JSON 词库订阅渠道的展示分类标签", IsBuiltin: true, IsActive: true, SortOrder: 1, UpdatedAt: now},
		{Code: "prompt_template_category", Name: "官方提示词模板分类", Description: "用于官方精选分镜与视觉提示词模板的场景分类", IsBuiltin: true, IsActive: true, SortOrder: 2, UpdatedAt: now},
		{Code: "media_modality", Name: "生成媒体模态", Description: "模型目录与提示词模板支持的生成媒体模态", IsBuiltin: true, IsActive: true, SortOrder: 3, UpdatedAt: now},
		{Code: "model_resolution", Name: "模型分辨率规格", Description: "视频与图像模型矩阵计价支持的分辨率规格", IsBuiltin: true, IsActive: true, SortOrder: 4, UpdatedAt: now},
		{Code: "provider_adapter", Name: "上游通道适配器", Description: "模型网关支持的上游商业通道协议适配器", IsBuiltin: true, IsActive: true, SortOrder: 5, UpdatedAt: now},
		{Code: "release_platform", Name: "客户端发布平台", Description: "桌面客户端安装包分发的目标操作系统平台", IsBuiltin: true, IsActive: true, SortOrder: 6, UpdatedAt: now},
	}
	for _, dt := range types {
		cp := dt
		s.dictTypes[cp.Code] = &cp
	}

	seedItems := []DictItem{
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

		{DictCode: "provider_adapter", ItemValue: "openai_chat", ItemLabel: "OpenAI Chat Completions (/v1/chat/completions)", TagColor: "geekblue", SortOrder: 1, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "openai_responses", ItemLabel: "OpenAI Responses (/v1/responses)", TagColor: "blue", SortOrder: 2, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "anthropic_messages", ItemLabel: "Anthropic Messages (/v1/messages)", TagColor: "orange", SortOrder: 3, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "gemini_generate", ItemLabel: "Google Gemini GenerateContent (/v1beta/models)", TagColor: "cyan", SortOrder: 4, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "openai_images", ItemLabel: "OpenAI Images 通用生图 (/v1/images/generations)", TagColor: "purple", SortOrder: 5, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "gemini_image", ItemLabel: "Google Gemini / Imagen 原生生图", TagColor: "cyan", SortOrder: 6, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "volc_seedream_image", ItemLabel: "字节火山即梦 / 豆包生图协议", TagColor: "blue", SortOrder: 7, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "aliyun_wanx_image", ItemLabel: "阿里百炼通义万相生图协议", TagColor: "gold", SortOrder: 8, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "flux_image", ItemLabel: "Black Forest Labs Flux 生图协议", TagColor: "cyan", SortOrder: 9, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "volc_seedance", ItemLabel: "字节火山方舟 Seedance 视频协议 (/api/v3)", TagColor: "blue", SortOrder: 10, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "aliyun_wan_video", ItemLabel: "阿里百炼万相 Wan 视频协议 (/api/v1)", TagColor: "gold", SortOrder: 11, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "kling_video", ItemLabel: "快手可灵 Kling 视频协议 (/v1/videos)", TagColor: "purple", SortOrder: 12, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "vidu_video", ItemLabel: "生数 Vidu 视频协议", TagColor: "purple", SortOrder: 13, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "minimax_hailuo_video", ItemLabel: "MiniMax 海螺视频协议", TagColor: "magenta", SortOrder: 14, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "openai_sora_video", ItemLabel: "OpenAI Videos (Sora) 视频协议", TagColor: "geekblue", SortOrder: 15, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "gemini_veo_video", ItemLabel: "Google Veo 视频协议", TagColor: "cyan", SortOrder: 16, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "openai_speech", ItemLabel: "OpenAI Speech 通用 TTS (/v1/audio/speech)", TagColor: "cyan", SortOrder: 17, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "minimax_tts", ItemLabel: "MiniMax Speech T2A 语音与声音复刻", TagColor: "cyan", SortOrder: 18, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "aliyun_cosyvoice", ItemLabel: "阿里百炼 CosyVoice / Qwen-TTS 协议", TagColor: "gold", SortOrder: 19, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "volc_openspeech", ItemLabel: "字节火山豆包语音合成 / 声音复刻协议", TagColor: "blue", SortOrder: 20, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "elevenlabs_tts", ItemLabel: "ElevenLabs Text-to-Speech 协议", TagColor: "cyan", SortOrder: 21, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "suno_music", ItemLabel: "Suno 音乐生成异步协议 (/suno/submit/music)", TagColor: "magenta", SortOrder: 22, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "minimax_music", ItemLabel: "MiniMax Music 配乐生成协议", TagColor: "magenta", SortOrder: 23, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "elevenlabs_sfx", ItemLabel: "ElevenLabs Sound Effects 音效生成协议", TagColor: "purple", SortOrder: 24, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "fal_audio_gen", ItemLabel: "Fal.ai / Stable Audio 通用音频生成协议", TagColor: "geekblue", SortOrder: 25, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "openai_transcriptions", ItemLabel: "OpenAI Transcriptions 通用语音识别 (/v1/audio/transcriptions)", TagColor: "green", SortOrder: 26, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "aliyun_paraformer_asr", ItemLabel: "阿里百炼 SenseVoice / Paraformer 语音识别", TagColor: "gold", SortOrder: 27, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "volc_auc_asr", ItemLabel: "字节火山大模型录音识别协议", TagColor: "blue", SortOrder: 28, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "sensevoice_asr", ItemLabel: "SenseVoice 兼容语音识别", TagColor: "green", SortOrder: 29, IsActive: true},
		{DictCode: "provider_adapter", ItemValue: "openai_compat", ItemLabel: "OpenAI 兼容网关 (openai_compat)", TagColor: "geekblue", SortOrder: 30, IsActive: true},

		{DictCode: "release_platform", ItemValue: "win32", ItemLabel: "Windows x64 (win32)", TagColor: "blue", SortOrder: 1, IsActive: true},
		{DictCode: "release_platform", ItemValue: "darwin", ItemLabel: "macOS Apple Silicon / Intel (darwin)", TagColor: "geekblue", SortOrder: 2, IsActive: true},
		{DictCode: "release_platform", ItemValue: "linux", ItemLabel: "Linux x64 (linux)", TagColor: "default", SortOrder: 3, IsActive: true},
	}

	for _, it := range seedItems {
		cp := it
		cp.ID = uuid.NewString()
		cp.UpdatedAt = now
		s.dictItems[cp.DictCode] = append(s.dictItems[cp.DictCode], &cp)
	}
}

func (s *Service) ListDictTypes(_ context.Context) ([]DictType, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]DictType, 0, len(s.dictTypes))
	for _, dt := range s.dictTypes {
		cp := *dt
		cp.ItemCount = len(s.dictItems[cp.Code])
		out = append(out, cp)
	}
	slices.SortFunc(out, func(a, b DictType) int {
		if a.SortOrder != b.SortOrder {
			return a.SortOrder - b.SortOrder
		}
		return strings.Compare(a.Code, b.Code)
	})
	return out, nil
}

func (s *Service) UpsertDictType(_ context.Context, in DictType) (DictType, error) {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	if in.Code == "" || in.Name == "" {
		return DictType{}, errs.BadRequest()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if existing, ok := s.dictTypes[in.Code]; ok {
		in.IsBuiltin = existing.IsBuiltin
		if in.SortOrder == 0 && existing.SortOrder != 0 {
			in.SortOrder = existing.SortOrder
		}
	} else if in.SortOrder == 0 {
		in.SortOrder = len(s.dictTypes) + 1
	}
	in.UpdatedAt = now
	cp := in
	s.dictTypes[cp.Code] = &cp
	s.persistDictTypeLocked(&cp)
	cp.ItemCount = len(s.dictItems[cp.Code])
	return cp, nil
}

func (s *Service) DeleteDictType(_ context.Context, code string) error {
	code = strings.TrimSpace(code)
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, ok := s.dictTypes[code]
	if !ok {
		return errs.NotFound()
	}
	if existing.IsBuiltin {
		return errs.Forbidden(errs.CodeBuiltinDictProtected)
	}
	delete(s.dictTypes, code)
	delete(s.dictItems, code)
	s.deletePersistedDictTypeLocked(code)
	return nil
}

func (s *Service) ListDictItems(_ context.Context, dictCode string, activeOnly bool) ([]DictItem, error) {
	dictCode = strings.TrimSpace(dictCode)
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := s.dictItems[dictCode]
	out := make([]DictItem, 0, len(list))
	for _, it := range list {
		if activeOnly && !it.IsActive {
			continue
		}
		out = append(out, *it)
	}
	slices.SortFunc(out, func(a, b DictItem) int {
		if a.SortOrder != b.SortOrder {
			return a.SortOrder - b.SortOrder
		}
		return strings.Compare(a.ItemValue, b.ItemValue)
	})
	return out, nil
}

func (s *Service) GetActiveDictOptionsMap(_ context.Context) map[string][]DictItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	res := make(map[string][]DictItem, len(s.dictTypes))
	for code, dt := range s.dictTypes {
		if !dt.IsActive {
			continue
		}
		items := s.dictItems[code]
		arr := make([]DictItem, 0, len(items))
		for _, it := range items {
			if it.IsActive {
				arr = append(arr, *it)
			}
		}
		slices.SortFunc(arr, func(a, b DictItem) int { return a.SortOrder - b.SortOrder })
		res[code] = arr
	}
	return res
}

func (s *Service) UpsertDictItem(_ context.Context, in DictItem) (DictItem, error) {
	in.DictCode = strings.TrimSpace(in.DictCode)
	in.ItemValue = strings.TrimSpace(in.ItemValue)
	in.ItemLabel = strings.TrimSpace(in.ItemLabel)
	if in.DictCode == "" || in.ItemValue == "" || in.ItemLabel == "" {
		return DictItem{}, errs.BadRequest()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.dictTypes[in.DictCode]; !exists {
		return DictItem{}, errs.NotFound()
	}
	now := time.Now()
	in.UpdatedAt = now
	list := s.dictItems[in.DictCode]
	for i, existing := range list {
		if (in.ID != "" && existing.ID == in.ID) || existing.ItemValue == in.ItemValue {
			in.ID = existing.ID
			if in.SortOrder == 0 && existing.SortOrder != 0 {
				in.SortOrder = existing.SortOrder
			}
			cp := in
			list[i] = &cp
			s.persistDictItemLocked(&cp)
			return cp, nil
		}
	}
	if in.ID == "" {
		in.ID = uuid.NewString()
	}
	if in.SortOrder == 0 {
		in.SortOrder = len(list) + 1
	}
	cp := in
	s.dictItems[in.DictCode] = append(list, &cp)
	s.persistDictItemLocked(&cp)
	return cp, nil
}

func (s *Service) DeleteDictItem(_ context.Context, dictCode, itemID string) error {
	dictCode = strings.TrimSpace(dictCode)
	itemID = strings.TrimSpace(itemID)
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.dictItems[dictCode]
	for i, it := range list {
		if it.ID == itemID {
			s.dictItems[dictCode] = append(list[:i], list[i+1:]...)
			s.deletePersistedDictItemLocked(dictCode, itemID)
			return nil
		}
	}
	return errs.NotFound()
}
