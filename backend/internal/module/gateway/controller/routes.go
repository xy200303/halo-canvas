package controller

import (
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"halo-canvas/internal/middleware"
)

func (h *Handler) RegisterRoutes(r *gin.Engine, access *middleware.Access) {
	// 1. Client & Personal Model Catalog / Usage Logs
	r.GET("/api/v1/models", access.Require("client:workspace"), h.ListClientModels)
	r.GET("/api/v1/me/usage-logs", access.AuthSession(), h.ListMyUsageLogs)

	// 2. Admin Model Catalog, Pricing Multipliers, Providers & Call Monitor
	adm := r.Group("/admin/api/v1")
	adm.GET("/models/presets", access.Require("models:read"), h.AdminGetPresets)
	adm.GET("/models/public-benchmarks", access.Require("models:read"), h.AdminListBenchmarks)
	adm.GET("/models/pricing-config", access.Require("models:read"), h.AdminGetPricingConfig)
	adm.PUT("/models/pricing-config", access.Require("models:write"), h.AdminUpdatePricingConfig)
	adm.POST("/models/sync-preview", access.Require("models:write"), h.AdminPreviewPriceSync)
	adm.POST("/models/sync-apply", access.Require("models:write"), h.AdminApplyPriceSync)

	adm.GET("/models", access.Require("models:read"), h.AdminListModels)
	adm.POST("/models", access.Require("models:write"), h.AdminUpsertModel)
	adm.DELETE("/models", access.Require("models:write"), h.AdminDeleteModel)
	adm.DELETE("/models/*modelKey", access.Require("models:write"), h.AdminDeleteModel)

	adm.GET("/providers", access.Require("models:read"), h.AdminListProviders)
	adm.POST("/providers", access.Require("models:write"), h.AdminUpsertProvider)
	adm.POST("/providers/discover", access.Require("models:write"), h.AdminDiscoverProviderModels)
	adm.POST("/providers/probe", access.Require("models:write"), h.AdminProbeProviderConnection)
	adm.DELETE("/providers/:id", access.Require("models:write"), h.AdminDeleteProvider)
	adm.POST("/providers/:id/test", access.Require("models:write"), h.AdminProbeProvider)

	adm.GET("/tasks", access.Require("models:read"), h.AdminListTasks)
	adm.POST("/tasks/:id/retry", access.Require("models:write"), h.AdminRetryTask)
	adm.POST("/tasks/:id/refund", access.Require("models:write"), h.AdminRefundTask)
	adm.DELETE("/tasks/:id", access.Require("models:write"), h.AdminDeleteTask)

	// 3. Transparent Native Multimodal Billing Gateway (/gw/*)
	gw := r.Group("/gw", access.AuthSession())

	// Text & Multimodal LLM
	gw.POST("/v1/chat/completions", func(c *gin.Context) {
		h.handleJSONSync(c, "openai_chat", "/chat/completions")
	})
	gw.POST("/v1/responses", func(c *gin.Context) {
		h.handleJSONSync(c, "openai_responses", "/responses")
	})
	gw.POST("/v1/messages", func(c *gin.Context) {
		h.handleJSONSync(c, "anthropic_messages", "/messages")
	})
	gw.POST("/v1beta/models/*modelAction", h.HandleGeminiPost)
	gw.POST("/v1/models/*modelAction", h.HandleGeminiPost)

	// Images & Audio
	gw.POST("/v1/images/generations", func(c *gin.Context) {
		h.handleImages(c, "/images/generations")
	})
	gw.POST("/v1/images/edits", func(c *gin.Context) {
		h.handleImages(c, "/images/edits")
	})
	gw.POST("/v1/audio/speech", h.handleAudioSpeech)
	gw.POST("/v1/audio/transcriptions", h.handleAudioTranscriptions)

	// Async Video Create & Poll Routes
	gw.POST("/api/v3/contents/generations/tasks", func(c *gin.Context) {
		h.handleVideoJSONCreate(c, videoCreateSpec{
			protocols:    []string{"volc_seedance"},
			rootSuffix:   "/api/v3",
			submitPath:   "/contents/generations/tasks",
			modelField:   "model",
			authMode:     "bearer",
			extractIDKey: []string{"id"},
		})
	})
	gw.GET("/api/v3/contents/generations/tasks/:taskId", func(c *gin.Context) {
		h.handleVideoPoll(c, c.Param("taskId"), "/api/v3", "/contents/generations/tasks/"+url.PathEscape(c.Param("taskId")), "seedance")
	})

	gw.POST("/api/v1/services/aigc/:service/video-synthesis", func(c *gin.Context) {
		svcName := c.Param("service")
		h.handleVideoJSONCreate(c, videoCreateSpec{
			protocols:    []string{"aliyun_wan_video"},
			rootSuffix:   "/api/v1",
			submitPath:   "/services/aigc/" + svcName + "/video-synthesis",
			modelField:   "model",
			authMode:     "dashscope",
			extractIDKey: []string{"output.task_id", "task_id", "id"},
		})
	})
	gw.GET("/api/v1/tasks/:taskId", func(c *gin.Context) {
		h.handleVideoPoll(c, c.Param("taskId"), "/api/v1", "/tasks/"+url.PathEscape(c.Param("taskId")), "wan")
	})

	for _, op := range []string{"text2video", "image2video"} {
		opCopy := op
		gw.POST("/v1/videos/"+opCopy, func(c *gin.Context) {
			h.handleVideoJSONCreate(c, videoCreateSpec{
				protocols:    []string{"kling_video"},
				rootSuffix:   "/v1",
				submitPath:   "/videos/" + opCopy,
				modelField:   "model_name",
				authMode:     "bearer",
				extractIDKey: []string{"data.task_id", "task_id", "id"},
			})
		})
		gw.GET("/v1/videos/"+opCopy+"/:taskId", func(c *gin.Context) {
			h.handleVideoPoll(c, c.Param("taskId"), "/v1", "/videos/"+opCopy+"/"+url.PathEscape(c.Param("taskId")), "kling")
		})
	}

	gw.POST("/v1/videos/generations", func(c *gin.Context) {
		h.handleVideoJSONCreate(c, videoCreateSpec{
			protocols:    []string{"grok_video", "grok2api_video", "openai_sora_video"},
			rootSuffix:   "/v1",
			submitPath:   "/videos/generations",
			modelField:   "model",
			authMode:     "bearer",
			extractIDKey: []string{"request_id", "id", "task_id"},
		})
	})

	gw.POST("/v1/videos", h.handleOpenAIVideosCreate)
	gw.GET("/v1/videos/:taskId", func(c *gin.Context) {
		h.handleVideoPoll(c, c.Param("taskId"), "/v1", "/videos/"+url.PathEscape(c.Param("taskId")), "openai_or_grok")
	})
	gw.GET("/v1/videos/:taskId/content", func(c *gin.Context) {
		h.handleOpenAIVideoContent(c, c.Param("taskId"))
	})

	gw.POST("/ent/v2/:operation", func(c *gin.Context) {
		op := c.Param("operation")
		h.handleVideoJSONCreate(c, videoCreateSpec{
			protocols:    []string{"vidu_video"},
			rootSuffix:   "/ent/v2",
			submitPath:   "/" + op,
			modelField:   "model",
			authMode:     "vidu_token",
			extractIDKey: []string{"task_id", "id"},
		})
	})
	gw.GET("/ent/v2/tasks/:taskId/creations", func(c *gin.Context) {
		h.handleVideoPoll(c, c.Param("taskId"), "/ent/v2", "/tasks/"+url.PathEscape(c.Param("taskId"))+"/creations", "vidu")
	})

	gw.POST("/v1/video_generation", func(c *gin.Context) {
		h.handleVideoJSONCreate(c, videoCreateSpec{
			protocols:    []string{"minimax_hailuo_video"},
			rootSuffix:   "/v1",
			submitPath:   "/video_generation",
			modelField:   "model",
			authMode:     "bearer",
			extractIDKey: []string{"task_id", "id"},
		})
	})
	gw.GET("/v1/query/video_generation", func(c *gin.Context) {
		tid := strings.TrimSpace(c.Query("task_id"))
		h.handleVideoPoll(c, tid, "/v1", "/query/video_generation?task_id="+url.QueryEscape(tid), "hailuo")
	})
	gw.GET("/v1/files/retrieve", h.handleHailuoFileRetrieve)

	gw.GET("/v1beta/*opPath", func(c *gin.Context) {
		opPath := strings.TrimPrefix(strings.TrimSpace(c.Param("opPath")), "/")
		h.handleVideoPoll(c, opPath, "/v1beta", "/"+opPath, "gemini_veo")
	})
}
