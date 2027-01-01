package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/weaveclip/server/internal/ai"
	"github.com/weaveclip/server/internal/config"
	"github.com/weaveclip/server/internal/database"
	"github.com/weaveclip/server/internal/effects"
	"gorm.io/gorm"

	"github.com/weaveclip/server/internal/handler"
	"github.com/weaveclip/server/internal/harness"
	"github.com/weaveclip/server/internal/jobs"
	"github.com/weaveclip/server/internal/media"
	"github.com/weaveclip/server/internal/metrics"
	"github.com/weaveclip/server/internal/middleware"
	"github.com/weaveclip/server/internal/queue"
	"github.com/weaveclip/server/internal/repository"
	"github.com/weaveclip/server/internal/service"
	"github.com/weaveclip/server/internal/storage"
	"github.com/weaveclip/server/internal/ws"
)

func main() {
	// Load .env if present (does not override existing env vars)
	_ = config.LoadEnv(".env")

	// 环境配置：默认 dev
	env := os.Getenv("APP_ENV")
	if env == "" {
		env = "dev"
	}

	cfg, err := config.Load(env)
	if err != nil {
		slog.Error("load config failed", "error", err)
		os.Exit(1)
	}

	gin.SetMode(cfg.Server.Mode)

	// JWT must be initialized for auth endpoints to work
	// 占位符字面量（${JWT_SECRET} 未被环境变量解析）视同未配置，防止出现跨部署可预测的密钥（工单 WO11-06）
	if cfg.JWT.Secret == "" || strings.Contains(cfg.JWT.Secret, "${") {
		slog.Error("JWT_SECRET is required; unresolved ${VAR} placeholder is rejected")
		os.Exit(1)
	}
	middleware.InitJWT(cfg.JWT.Secret, cfg.JWT.Expiry)

	// Database (non-mock: exit on failure; mock: return nil)
	db := database.MustConnect(cfg)

	// 对象存储（B05）：优先 MinIO；不可用或 mock 模式回落本地磁盘存储
	mockRoot := os.Getenv("MOCK_STORAGE_DIR")
	if mockRoot == "" {
		mockRoot = "./.mock-storage"
	}
	store, mockStorageRoot, err := storage.Init(cfg.Storage, mockRoot, os.Getenv("MOCK_STORAGE_PUBLIC_BASE"), slog.Default())
	if err != nil {
		slog.Error("storage init failed", "error", err)
		os.Exit(1)
	}
	if ls, ok := store.(*storage.LocalDiskStorage); ok {
		ls.SetSignKey(cfg.JWT.Secret)
	}

	// 生产防护（工单 WO11-06/07）：prod 禁止本地磁盘回落（回落会注册无鉴权直传端点）、
	// 禁止 MOCK_MODE；CORS 未配置时大声警告
	if env == "prod" && mockStorageRoot != "" {
		slog.Error("APP_ENV=prod requires object storage (MinIO/S3); local-disk fallback is rejected")
		os.Exit(1)
	}
	if database.IsMockMode() && env == "prod" {
		slog.Error("MOCK_MODE cannot be enabled with APP_ENV=prod")
		os.Exit(1)
	}
	if len(cfg.CORS.AllowedOrigins) == 0 {
		slog.Warn("CORS allowed_origins is empty: all origins allowed; configure cors.allowed_origins for production")
	}

	// HTTP 服务
	r := gin.New()
	r.Use(gin.Recovery(), middleware.Recover(), middleware.RequestID(), middleware.Logger(),
		middleware.Metrics(),
		middleware.CORS(cfg.CORS.AllowedOrigins), middleware.Security(),
		// 限流（每 IP 令牌桶）与请求体上限：JSON 接口 10MB；大文件直传与 WS 豁免（工单 WO11-04）
		middleware.BodyLimit(10<<20), middleware.RateLimit(20, 40),
		middleware.RequestTimeout(cfg.EffectiveRequestTimeout()))

	// Handlers
	healthHandler := handler.NewHealthHandler(db, cfg.Redis.Addr, store)

	// Project 仓库 + 服务（分层治理：handler 不再直连 DB）
	var projectRepo repository.ProjectRepository
	if db != nil {
		projectRepo = repository.NewGormProjectRepo(db)
	} else {
		projectRepo = repository.NewMockProjectRepo()
	}
	projectService := service.NewProjectService(projectRepo)
	projectHandler := handler.NewProjectHandler(projectService)

	var userRepo service.UserRepository
	if db != nil {
		userRepo = service.NewGormUserRepo(db)
	} else {
		userRepo = service.NewMockUserRepo()
	}
	authService := service.NewAuthService(userRepo)
	authHandler := handler.NewAuthHandler(authService)

	// 支付（Billing）：Stripe Checkout 下单 + Webhook 验签履约；未配置密钥时仅可查套餐/订单，下单返回 503
	var orderRepo repository.OrderRepository
	if db != nil {
		orderRepo = repository.NewGormOrderRepo(db)
	} else {
		orderRepo = repository.NewMockOrderRepo()
	}
	billingService := service.NewBillingService(orderRepo, userRepo, service.BillingConfig{
		StripeSecretKey:     cfg.Billing.StripeSecretKey,
		StripeWebhookSecret: cfg.Billing.StripeWebhookSecret,
		StripeAPIBase:       cfg.Billing.StripeAPIBase,
		SuccessURL:          cfg.Billing.SuccessURL,
		CancelURL:           cfg.Billing.CancelURL,
	})
	billingHandler := handler.NewBillingHandler(billingService)

	// 统一身份认证（Cloudflare Worker + D1）：AUTH_MODE=cloudflare 时 Go 只验签微服务签发的 JWT
	// 并把 cf_sub 桥接为本地 users.id；local 模式保留 /api/auth/register|login 供本地开发与单测使用。
	authMode := strings.ToLower(strings.TrimSpace(os.Getenv("AUTH_MODE")))
	if authMode == "" {
		authMode = middleware.AuthModeLocal
	}
	if authMode != middleware.AuthModeLocal && authMode != middleware.AuthModeCloudflare {
		slog.Error("invalid AUTH_MODE (expected local|cloudflare)", "auth_mode", authMode)
		os.Exit(1)
	}
	if env == "prod" && authMode != middleware.AuthModeCloudflare {
		slog.Error("APP_ENV=prod requires AUTH_MODE=cloudflare (unified identity service)")
		os.Exit(1)
	}
	var cfProvisioner middleware.CFUserProvisioner
	if authMode == middleware.AuthModeCloudflare {
		cfProvisioner = service.NewCFUserService(userRepo)
	}
	middleware.InitAuthMode(authMode, cfProvisioner)
	if authMode == middleware.AuthModeCloudflare {
		// 验签公钥：CF_AUTH_PUBLIC_KEY_PEM（SPKI PEM）或 CF_AUTH_JWKS_URL（Worker /v1/auth/keys）。
		// 桌面端（APP_ENV=desktop）只内置公钥，禁止回退到 HS256 对称密钥。
		cfPubPem := strings.TrimSpace(os.Getenv("CF_AUTH_PUBLIC_KEY_PEM"))
		cfJwks := strings.TrimSpace(os.Getenv("CF_AUTH_JWKS_URL"))
		if err := middleware.InitCFAuth(cfPubPem, cfJwks, env == "desktop" || cfPubPem != "" || cfJwks != ""); err != nil {
			slog.Error("invalid Cloudflare auth key configuration", "error", err)
			os.Exit(1)
		}
		cfKeyMode := "hs256-fallback"
		switch {
		case cfPubPem != "":
			cfKeyMode = "es256-static-key"
		case cfJwks != "":
			cfKeyMode = "es256-jwks"
		}
		slog.Info("cloudflare auth verification configured", "mode", cfKeyMode, "hs256_fallback", cfPubPem == "" && cfJwks == "")
	}
	slog.Info("auth mode configured", "auth_mode", authMode)

	var assetRepo repository.AssetRepository
	if db != nil {
		assetRepo = repository.NewGormAssetRepo(db)
	} else {
		assetRepo = repository.NewMockAssetRepo(handler.MockAssets())
	}
	assetService := service.NewAssetService(assetRepo, projectService)
	uploadService := service.NewUploadService(assetRepo, projectService, store,
		cfg.FFmpeg.FFprobePath, cfg.FFmpeg.BinaryPath)
	assetHandler := handler.NewAssetHandler(assetService, uploadService)

	// Timeline 版本化持久化（B09）
	var timelineRepo repository.TimelineRepository
	if db != nil {
		timelineRepo = repository.NewGormTimelineRepo(db)
	} else {
		timelineRepo = repository.NewMockTimelineRepo()
	}
	timelineService := service.NewTimelineService(timelineRepo, projectService)
	timelineHandler := handler.NewTimelineHandler(timelineService)
	// OpenFilm Protocol 0.1 互通（WO16）
	interchangeService := service.NewInterchangeService(projectService, assetRepo, uploadService, timelineService, store)
	interchangeHandler := handler.NewInterchangeHandler(interchangeService)

	// AI 链路（B10-B13）：有 key 走真实 LLM，否则 mock 客户端 + 启发式
	llmClient := ai.BuildLLMClient(ai.LLMConfig{
		Provider:         cfg.AI.Provider,
		OpenAIKey:        cfg.AI.OpenAIKey,
		OpenAIBaseURL:    cfg.AI.OpenAIBaseURL,
		OpenAIModel:      cfg.AI.OpenAIModel,
		AnthropicKey:     cfg.AI.AnthropicKey,
		AnthropicBaseURL: cfg.AI.AnthropicBaseURL,
		AnthropicModel:   cfg.AI.AnthropicModel,
	})
	pipeline := ai.NewPipeline(llmClient)
	if _, isMock := llmClient.(*ai.MockLLM); isMock {
		pipeline.EnableHeuristic = true
	}

	// BYOK：用户在设置里填入自己的模型密钥时，按用户解析模型（桌面端密钥只存本机）。
	// 对话（harness.LLM）、一句话生成（ai.Pipeline）、四幕大纲（ai.LLMClient）与 Whisper 转写共用这份配置。
	aiSettings := service.NewAISettingsService(func() *gorm.DB { return db })

	var generationRepo repository.GenerationRepository
	if db != nil {
		generationRepo = repository.NewGormGenerationRepo(db)
	} else {
		generationRepo = repository.NewMockGenerationRepo()
	}
	generateService := service.NewGenerateService(generationRepo, projectService, assetRepo, timelineService, pipeline)
	generateService.WithMediaTools(store, cfg.AI.OpenAIKey, cfg.AI.OpenAIBaseURL)
	generateService.SetPipelineResolver(func(userID uint) *ai.Pipeline {
		if client := aiSettings.LLMClientFor(userID); client != nil {
			return ai.NewPipeline(client)
		}
		return nil
	})
	generateService.SetWhisperResolver(aiSettings.WhisperConfigFor)
	generateHandler := handler.NewGenerateHandler(generateService)
	aiHandler := handler.NewAIHandler(llmClient)
	aiHandler.SetLLMResolver(aiSettings.LLMClientFor)

	var editRepo repository.EditRepository
	if db != nil {
		editRepo = repository.NewGormEditRepo(db)
	} else {
		editRepo = repository.NewMockEditRepo()
	}
	// Agent Harness：配置了 OPENAI/ANTHROPIC 密钥（或用户自定义 BYOK）时，对话编辑走 tool calling 多轮；
	// 未配置时 llmClient 为 MockLLM，沿用启发式链路。
	agentLLM := harness.FromEnv()
	if agentLLM != nil {
		slog.Info("agent harness enabled for chat editing", "llm", agentLLM.Name())
	}
	chatService := service.NewChatServiceWithAgent(projectService, assetRepo, timelineService, editRepo, llmClient, agentLLM)
	// BYOK：对话按用户解析 harness 模型（与生成/大纲共用同一份 aiSettings）
	chatService.SetAgentLLMResolver(aiSettings.LLMFor)
	chatHandler := handler.NewChatHandler(chatService)
	aiSettingsHandler := handler.NewAISettingsHandler(aiSettings)

	// 云端模板（内置模板 + 用户自建模板）：启动时幂等写入内置目录
	var templateRepo repository.TemplateRepository
	if db != nil {
		templateRepo = repository.NewGormTemplateRepo(db)
	} else {
		templateRepo = repository.NewMockTemplateRepo()
	}
	templateService := service.NewTemplateService(templateRepo)
	if err := templateService.SeedBuiltin(); err != nil {
		slog.Error("failed to seed builtin templates", "error", err)
		os.Exit(1)
	}
	templateHandler := handler.NewTemplateHandler(templateService)

	// 异步任务队列（B14/B15）：mock 模式内联执行，真实模式仅入队由 worker 消费
	var taskQueue *queue.Queue
	if database.IsMockMode() {
		taskQueue = queue.New("") // 空地址 = 内联执行器
	} else {
		taskQueue = queue.NewWithAuth(cfg.Redis.Addr, cfg.Redis.Password, cfg.Redis.DB)
	}
	var taskRepo repository.TaskResultRepository
	if db != nil {
		taskRepo = repository.NewGormTaskResultRepo(db)
	} else {
		taskRepo = repository.NewMockTaskResultRepo()
	}
	tools, toolsOK := media.LookupTools(cfg.FFmpeg.FFprobePath, cfg.FFmpeg.BinaryPath)
	visionClient := ai.AsVisionClient(llmClient)
	jobs.Register(taskQueue, jobs.Deps{
		Tasks:          taskRepo,
		Assets:         assetRepo,
		Store:          store,
		Tools:          tools,
		ToolsOK:        toolsOK,
		LLM:            llmClient,
		Vision:         visionClient,
		WhisperAPIKey:  cfg.AI.OpenAIKey,
		WhisperBaseURL: cfg.AI.OpenAIBaseURL,
		// BYOK：分析任务按项目属主解析 Whisper 配置（桌面端单机为内联执行，与 server 同进程）
		WhisperResolver: func(projectID uint) (string, string) {
			p, err := projectRepo.Get(projectID)
			if err != nil || p == nil {
				return "", ""
			}
			return aiSettings.WhisperConfigFor(p.UserID)
		},
	})
	analyzeService := service.NewAnalyzeService(taskRepo, projectService, assetRepo, taskQueue)
	analyzeHandler := handler.NewAnalyzeHandler(analyzeService)

	// 渲染链路 + WebSocket（B18/B19）
	hub := ws.NewHub()
	var renderRepo repository.RenderRepository
	if db != nil {
		renderRepo = repository.NewGormRenderRepo(db)
	} else {
		renderRepo = repository.NewMockRenderRepo()
	}
	var renderNotifier ws.RenderNotifier
	var renderNotifyFinal ws.RenderNotifier
	if database.IsMockMode() || database.IsSQLite(db) {
		// mock / 桌面单机模式内联执行：Hub 本进程直推（终态用阻塞投递，工单 WO8-15）
		renderNotifier = hub.Broadcast
		renderNotifyFinal = func(id string, payload any) {
			hub.BroadcastBlocking(id, payload, 5*time.Second)
		}
	} else {
		// worker 跨进程执行：Redis pub/sub → 桥接 → Hub
		renderNotifier = ws.RedisNotifierAuth(cfg.Redis.Addr, cfg.Redis.Password, cfg.Redis.DB)
		renderNotifyFinal = ws.RedisNotifierAuth(cfg.Redis.Addr, cfg.Redis.Password, cfg.Redis.DB)
		go ws.StartRedisBridgeAuth(cfg.Redis.Addr, cfg.Redis.Password, cfg.Redis.DB, hub)
	}
	// 特效模式渲染执行器（WO17）：OpenFilm 管线适配层；不可用时特效任务明确失败
	effectsRunner := effects.FromConfig(cfg.Effects.RendererDir, cfg.Effects.NodePath, cfg.Effects.BrowsersPath)
	jobs.HandleRender(taskQueue, jobs.RenderDeps{
		Renders:     renderRepo,
		Effects:     effectsRunner,
		Store:       store,
		Tools:       tools,
		ToolsOK:     toolsOK,
		Notify:      renderNotifier,
		NotifyFinal: renderNotifyFinal,
		LoadTimeline: func(projectID uint, version int) ([]byte, error) {
			t, err := timelineService.GetVersionInternal(projectID, version)
			if err != nil {
				return nil, err
			}
			return []byte(t.TimelineJSON), nil
		},
	})
	renderService := service.NewRenderService(renderRepo, projectService, timelineService, assetRepo, taskQueue)
	renderService.SetEffectsAvailability(effectsRunner.Available)
	renderHandler := handler.NewRenderHandler(renderService, store)
	wsHandler := handler.NewWSHandler(hub, renderRepo, projectService)

	// 可观测性：Prometheus 文本指标（HTTP 计数/耗时、队列入队/处理计数、队列实时深度）
	metricsHandler := handler.NewMetricsHandler(metrics.Default(), os.Getenv("METRICS_TOKEN"), taskQueue)

	// 路由注册
	api := r.Group("/api")
	{
		api.GET("/health", healthHandler.Check)
		api.GET("/metrics", metricsHandler.Metrics)

		// 本地磁盘存储的回环直传端点（仅 mock 存储模式注册）
		if mockStorageRoot != "" {
			msHandler := handler.NewMockStorageHandler(mockStorageRoot, cfg.JWT.Secret)
			api.Any("/mock-storage/*key", msHandler.Handle)
		}

		auth := api.Group("/auth")
		{
			// 本地模式保留邮箱密码注册/登录；cloudflare 模式下账号统一由认证微服务签发，
			// 这两个端点不再注册（404），避免绕过统一认证。
			if authMode == middleware.AuthModeLocal {
				auth.POST("/register", authHandler.Register)
				auth.POST("/login", authHandler.Login)
			}
			auth.GET("/me", middleware.Auth(), authHandler.Me)
		}

		// 支付：套餐目录与 Webhook 公开（Webhook 用 Stripe-Signature 验签，不走 JWT）
		api.GET("/billing/plans", billingHandler.Plans)
		api.POST("/billing/webhook", billingHandler.Webhook)
		billing := api.Group("/billing", middleware.Auth())
		{
			billing.GET("/subscription", billingHandler.Subscription)
			billing.GET("/orders", billingHandler.Orders)
			billing.POST("/checkout", billingHandler.Checkout)
		}

		projects := api.Group("/projects")
		projects.Use(middleware.Auth())
		{
			projects.GET("", projectHandler.List)
			projects.POST("", projectHandler.Create)
			projects.GET("/:id", projectHandler.Get)
			projects.PATCH("/:id", projectHandler.Update)
			projects.DELETE("/:id", projectHandler.Delete)
			projects.GET("/:id/assets", assetHandler.List)
			projects.POST("/:id/assets", assetHandler.Create)
			projects.POST("/:id/assets/presign", assetHandler.Presign)
			projects.POST("/:id/assets/confirm", assetHandler.Confirm)
			projects.GET("/:id/timeline", timelineHandler.Get)
			projects.GET("/:id/timeline/versions", timelineHandler.ListVersions)
			projects.PUT("/:id/timeline", timelineHandler.Save)
			projects.POST("/:id/interchange/openfilm/import", interchangeHandler.ImportOpenFilm)
			projects.POST("/:id/interchange/openfilm/export", interchangeHandler.ExportOpenFilm)
			projects.POST("/:id/generate", generateHandler.Start)
			aiRoutes := api.Group("/ai", middleware.Auth())
			{
				aiRoutes.POST("/outline", aiHandler.Outline)
			}
			projects.POST("/:id/chat", chatHandler.Chat)
			settings := api.Group("/settings", middleware.Auth())
			{
				settings.GET("/ai", aiSettingsHandler.Get)
				settings.PUT("/ai", aiSettingsHandler.Save)
			}
			projects.POST("/:id/analyze", analyzeHandler.Start)
			projects.GET("/:id/analysis", analyzeHandler.Status)
			projects.POST("/:id/render", renderHandler.Start)
		}
		templates := api.Group("/templates", middleware.Auth())
		{
			templates.GET("", templateHandler.List)
			templates.POST("", templateHandler.Create)
			templates.DELETE("/:id", templateHandler.Delete)
		}
		api.GET("/assets/:id", middleware.Auth(), assetHandler.Get)
		api.GET("/assets/:id/stream", middleware.Auth(), assetHandler.Stream)
		api.DELETE("/assets/:id", middleware.Auth(), assetHandler.Delete)
		api.GET("/generations/:id", middleware.Auth(), generateHandler.Get)
		api.GET("/renders/:id", middleware.Auth(), renderHandler.Get)
		api.GET("/renders/:id/download", middleware.Auth(), renderHandler.Download)
	}

	// WebSocket 渲染进度（D2 裁定路径）
	r.GET("/ws/render/:renderId", middleware.WSQueryAuth(), wsHandler.Render)

	// 桌面端：Go 进程直接托管打包好的官网 + 编辑器（STATIC_DIR，默认 ../web/dist 或 ./static），
	// 这样登录 / Google 授权的 origin 是 http://127.0.0.1:<port>，可加入 Google 授权来源与 Worker CORS。
	if staticDir := resolveStaticDir(os.Getenv("STATIC_DIR")); staticDir != "" {
		serveSPA(r, staticDir)
		slog.Info("serving frontend from", "dir", staticDir)
	}

	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	if env == "desktop" {
		// 桌面 sidecar 只对本机开放，避免局域网直接打到未走网关的 API / mock-storage。
		addr = fmt.Sprintf("127.0.0.1:%d", cfg.Server.Port)
	}
	slog.Info("server starting", "addr", addr, "env", env, "mode", cfg.Server.Mode)

	// 优雅停机（工单 WO11-03）：SIGINT/SIGTERM 后停止接收新请求，等待在途请求完成（15s 上限）
	srv := &http.Server{Addr: addr, Handler: r}
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server stopped", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	slog.Info("server shutting down")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		slog.Error("server shutdown error", "error", err)
	}
	slog.Info("server exited")
}

// resolveStaticDir 返回可用的前端静态目录；不存在返回空串（纯 API 模式）。
func resolveStaticDir(env string) string {
	candidates := []string{}
	if strings.TrimSpace(env) != "" {
		candidates = append(candidates, env)
	}
	candidates = append(candidates, "static", "../web/dist", "./web/dist")
	for _, dir := range candidates {
		if st, err := os.Stat(filepath.Join(dir, "index.html")); err == nil && !st.IsDir() {
			return dir
		}
	}
	return ""
}

// serveSPA 托管单页应用：/api、/ws 之外的非资源路径回退到 index.html。
func serveSPA(r *gin.Engine, dir string) {
	fileServer := http.FileServer(http.Dir(dir))
	r.NoRoute(func(c *gin.Context) {
		p := c.Request.URL.Path
		if strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/ws/") {
			c.JSON(http.StatusNotFound, gin.H{"code": "NOT_FOUND", "message": "route not found"})
			return
		}
		if p != "/" {
			if _, err := os.Stat(filepath.Join(dir, filepath.Clean(p))); err == nil {
				fileServer.ServeHTTP(c.Writer, c.Request)
				return
			}
		}
		c.Header("Cache-Control", "no-cache")
		http.ServeFile(c.Writer, c.Request, filepath.Join(dir, "index.html"))
	})
}
