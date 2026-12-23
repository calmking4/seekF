package router

import (
	"seekF-backend/internal/controllers/admin"
	"seekF-backend/internal/controllers/user"
	"seekF-backend/internal/middlewares"
	"seekF-backend/internal/pkg/constants"
	"seekF-backend/internal/pkg/observability"
	businessmetrics "seekF-backend/internal/pkg/observability/metrics"
	"seekF-backend/internal/pkg/websocket"

	"github.com/gin-contrib/pprof"
	"github.com/gin-gonic/gin"
)

// SetupRouter 注册业务、管理及指标路由，并安装统一请求中间件。
func SetupRouter(
	authController *user.AuthController,
	userInfoController *user.UserInfoController,
	sessionController *user.SessionController,
	messageController *user.MessageController,
	fileController *user.FileController,
	wsController *user.WsController,
	aichatController *user.AIChatController,
	knowledgeController *user.KnowledgeController,
	discoverController *user.DiscoverController,
	followController *user.FollowController,
	notificationController *user.NotificationController,
	adminController *admin.AdminController,
	supportController *user.SupportController,
	blockController *user.BlockController,
) *gin.Engine {
	httpMetrics := businessmetrics.NewHTTPMetrics()
	metrics := observability.NewMetrics(
		httpMetrics.RequestsCollector(),
		httpMetrics.DurationCollector(),
		businessmetrics.NewOnlineUsersCollector(func() int {
			if websocket.ChatServer == nil {
				return 0
			}
			return websocket.ChatServer.OnlineCount()
		}),
		businessmetrics.NewDiscoverOutboxCollector(),
		businessmetrics.NewDiscoverActionsCollector(),
		businessmetrics.NewDiscoverFeedFallbacksCollector(),
		businessmetrics.NewDiscoverActivityCollector(),
		businessmetrics.NewDiscoverDistributionCollector(),
	)
	r := gin.New()

	// 按请求处理顺序注册全局中间件。
	r.Use(
		middlewares.HTTPTracingMiddleware(),
		gin.Logger(),
		middlewares.HTTPMetricsMiddleware(httpMetrics),
		gin.Recovery(),
	)
	r.GET("/metrics", gin.WrapH(metrics.Handler()))

	// 访问路径http://localhost:8080/debug/pprof/
	pprof.Register(r)

	// 添加CORS中间件
	r.Use(middlewares.CORSMiddleware())

	// 支付宝异步通知独立于用户会话，使用RSA2签名验证。
	r.POST("/payment/alipay/notify", supportController.AlipayNotify)

	// 管理端接口。
	adminGroup := r.Group("/admin")
	adminGroup.POST("/login", middlewares.AuthRequest(constants.AuthPassword), adminController.Login)
	adminGroup.POST("/logout", adminController.Logout)

	adminGroup.Use(adminController.RequireAdmin())
	adminGroup.GET("/me", adminController.Me)
	adminGroup.GET("/overview", adminController.Overview)
	adminGroup.POST("/discover/posts", adminController.ListDiscoverReview)
	adminGroup.POST("/discover/detail", adminController.DiscoverReviewDetail)
	adminGroup.POST("/discover/review", adminController.ReviewDiscoverPost)
	adminGroup.GET("/discover/media", adminController.DiscoverReviewMedia)
	adminGroup.GET("/system", adminController.System)
	adminGroup.POST("/support/orders", adminController.ListSupportOrders)
	adminGroup.POST("/support/withdrawals", adminController.SupportWithdrawals)
	adminGroup.POST("/support/accounts", adminController.SupportAccounts)
	adminGroup.POST("/support/reconcile", adminController.ReconcileSupportSettlement)
	adminGroup.POST("/support/refund/review", adminController.ReviewSupportRefund)

	// 用户端接口
	userGroup := r.Group("/user")
	{
		// 无需认证的接口
		userGroup.POST("/register", middlewares.AuthRequest(constants.AuthCode), authController.Register)
		userGroup.POST("/login", middlewares.AuthRequest(constants.AuthPassword), authController.Login)
		userGroup.POST("/sendVerifyCode", middlewares.AuthRequest(constants.AuthSend), authController.SendVerifyCode)
		userGroup.POST("/loginByCode", middlewares.AuthRequest(constants.AuthCode), authController.LoginByCode)
		userGroup.GET("/github/login", authController.GithubLogin)
		userGroup.GET("/github/callback", authController.GithubCallback)
		userGroup.GET("/gitee/login", authController.GiteeLogin)
		userGroup.GET("/gitee/callback", authController.GiteeCallback)

		// 需要认证的接口
		protectedGroup := userGroup.Group("")
		protectedGroup.Use(middlewares.Auth())
		{
			protectedGroup.POST("/logout", authController.Logout)
			// 用户信息
			protectedGroup.POST("/userinfo/getUserinfo", userInfoController.GetUserInfo)
			protectedGroup.POST("/userinfo/getMyInfo", userInfoController.GetMyInfo)
			protectedGroup.POST("/userinfo/updateUserInfo", userInfoController.UpdateUserInfo)

			// 用户黑名单
			protectedGroup.POST("/block/set", blockController.Set)
			protectedGroup.POST("/block/status", blockController.Status)
			protectedGroup.POST("/block/list", blockController.List)

			// 会话
			protectedGroup.POST("/session/openSession", sessionController.OpenSession)
			protectedGroup.POST("/session/getSessionList", sessionController.GetSessionList)
			protectedGroup.POST("/session/deleteSession", sessionController.DeleteSession)
			protectedGroup.POST("/session/unread", sessionController.Unread)
			protectedGroup.POST("/session/read", sessionController.Read)
			protectedGroup.POST("/session/pin", sessionController.Pin)
			protectedGroup.POST("/session/checkOpenSessionAllowed", sessionController.CheckOpenSessionAllowed)
			// 消息
			protectedGroup.POST("/message/getUserMessageList", messageController.GetUserMessageList)

			protectedGroup.POST("/message/recall", messageController.RecallMessage)
			protectedGroup.POST("/message/delete", messageController.DeleteMessage)
			protectedGroup.POST("/message/search", messageController.SearchMessages)
			protectedGroup.POST("/message/searchSuggestions", messageController.SearchMessageSuggestions)
			// 文件上传
			protectedGroup.GET("/file/view", fileController.ViewDiscoverFile)
			protectedGroup.POST("/file/assets/status", fileController.DiscoverAssetStates)
			protectedGroup.POST("/file/upload", fileController.UploadFile)
			protectedGroup.POST("/file/upload/init", fileController.InitMultipartUpload)
			protectedGroup.POST("/file/upload/chunk", fileController.UploadPart)
			protectedGroup.POST("/file/upload/status", fileController.ListUploadParts)
			protectedGroup.POST("/file/upload/complete", fileController.CompleteMultipartUpload)
			protectedGroup.POST("/file/upload/abort", fileController.AbortMultipartUpload)
			protectedGroup.POST("/file/delete", fileController.DeleteFile)
			// WebSocket
			protectedGroup.GET("/ws/login", wsController.WsLogin)
			protectedGroup.POST("/ws/logout", wsController.WsLogout)
			// AI Chat
			protectedGroup.POST("/aichat/createSession", aichatController.CreateSession)
			protectedGroup.POST("/aichat/getSessionList", aichatController.GetSessionList)
			protectedGroup.POST("/aichat/getMessageHistory", aichatController.GetMessageHistory)
			protectedGroup.POST("/aichat/startGeneration", middlewares.AIRequest(false), aichatController.StartGeneration)
			protectedGroup.GET("/aichat/streamInfo", aichatController.GetStreamInfo)
			protectedGroup.GET("/aichat/stream", aichatController.StreamGeneration)
			protectedGroup.POST("/aichat/deleteSession", aichatController.DeleteSession)
			protectedGroup.POST("/aichat/tts", middlewares.AIRequest(true), aichatController.TextToSpeech)
			protectedGroup.POST("/aichat/asr", middlewares.AIRequest(true), aichatController.SpeechToText)
			// Knowledge Base
			protectedGroup.POST("/knowledge/add", middlewares.AIRequest(true), knowledgeController.AddDocument)
			protectedGroup.POST("/knowledge/list", knowledgeController.ListDocuments)
			protectedGroup.POST("/knowledge/remove", knowledgeController.RemoveDocument)
			protectedGroup.POST("/knowledge/retry", middlewares.AIRequest(true), knowledgeController.RetryDocument)
			protectedGroup.GET("/knowledge/download", knowledgeController.DownloadDocument)
			protectedGroup.POST("/knowledge/content", knowledgeController.GetDocumentContent)
			// Discover
			protectedGroup.POST("/discover/create", discoverController.CreatePost)
			protectedGroup.POST("/discover/ai-suggestions", middlewares.AIRequest(true), discoverController.SuggestCreation)
			protectedGroup.POST("/discover/update", discoverController.UpdatePost)
			protectedGroup.POST("/discover/works", discoverController.ListOwnWorks)
			protectedGroup.POST("/discover/visibility", discoverController.SetPostVisibility)
			protectedGroup.POST("/discover/delete", discoverController.DeletePost)
			protectedGroup.POST("/discover/feed", discoverController.ListFeed)
			protectedGroup.POST("/discover/following/updates", discoverController.FollowingUpdates)
			protectedGroup.POST("/discover/following/read", discoverController.ReadFollowingUpdates)
			protectedGroup.POST("/discover/click", discoverController.RecordClick)
			protectedGroup.POST("/discover/analytics", discoverController.CreatorAnalytics)
			protectedGroup.POST("/discover/share", discoverController.RecordShare)
			protectedGroup.POST("/discover/feedback", discoverController.SetFeedback)
			protectedGroup.POST("/discover/search", discoverController.SearchPosts)
			protectedGroup.POST("/discover/search/image", middlewares.AIRequest(true), discoverController.SearchPostsByImage)
			protectedGroup.POST("/discover/profile", discoverController.GetUserProfile)
			protectedGroup.POST("/discover/liked-list", discoverController.ListLikedPosts)
			protectedGroup.POST("/discover/detail", discoverController.GetPostDetail)
			protectedGroup.POST("/discover/like/set", discoverController.SetPostLike)
			protectedGroup.POST("/discover/comment/like/set", discoverController.SetCommentLike)
			protectedGroup.POST("/discover/comment/threads", discoverController.ListCommentThreads)
			protectedGroup.POST("/discover/comment/replies", discoverController.ListCommentReplies)
			protectedGroup.POST("/discover/comment/add", discoverController.AddComment)
			protectedGroup.POST("/discover/comment/list", discoverController.ListComments)
			protectedGroup.POST("/discover/comment/ai", middlewares.AIRequest(false), discoverController.AddAIComment)
			// 收藏夹
			protectedGroup.POST("/discover/folder/create", discoverController.CreateFolder)
			protectedGroup.POST("/discover/folder/update", discoverController.UpdateFolder)
			protectedGroup.POST("/discover/folder/delete", discoverController.DeleteFolder)
			protectedGroup.POST("/discover/folder/list", discoverController.ListFolders)
			protectedGroup.POST("/discover/folder/detail", discoverController.GetFolderDetail)
			// 收藏
			protectedGroup.POST("/discover/collect", discoverController.CollectPost)
			protectedGroup.POST("/discover/uncollect", discoverController.UncollectPost)
			protectedGroup.POST("/discover/check-collected", discoverController.CheckCollected)
			protectedGroup.POST("/discover/collected-list", discoverController.ListCollectedPosts)
			// 创作者助力
			protectedGroup.POST("/support/settlement/summary", supportController.SettlementSummary)
			protectedGroup.POST("/support/settlement/account", supportController.SettlementAccount)
			protectedGroup.POST("/support/settlement/bind", supportController.BindSettlementAccount)
			protectedGroup.POST("/support/withdraw/create", supportController.CreateWithdrawal)
			protectedGroup.POST("/support/withdraw/list", supportController.ListWithdrawals)
			protectedGroup.POST("/support/settlement/ledger", supportController.SettlementLedger)
			protectedGroup.POST("/support/creator/info", supportController.GetCreator)
			protectedGroup.POST("/support/creator/save", supportController.SaveActivate)
			protectedGroup.POST("/support/creator/income", supportController.GetIncome)
			protectedGroup.POST("/support/creator/records", supportController.ListReceivedOrders)
			protectedGroup.POST("/support/order/create", supportController.CreateOrder)
			protectedGroup.POST("/support/order/info", supportController.GetOrder)
			protectedGroup.POST("/support/order/pay", supportController.PayOrder)
			protectedGroup.POST("/support/order/list", supportController.ListOrders)
			protectedGroup.POST("/support/refund/apply", supportController.RequestRefund)
			protectedGroup.POST("/support/entitlement/list", supportController.ListEntitlements)
			// 关注
			protectedGroup.POST("/follow/toggle", followController.ToggleFollow)
			protectedGroup.POST("/follow/counts", followController.GetFollowCounts)
			protectedGroup.POST("/follow/list-following", followController.ListFollowing)
			protectedGroup.POST("/follow/list-followers", followController.ListFollowers)
			// 通知
			protectedGroup.POST("/notification/list", notificationController.ListNotifications)
			protectedGroup.POST("/notification/unread-count", notificationController.GetUnreadCount)
			protectedGroup.POST("/notification/read", notificationController.MarkAsRead)
			protectedGroup.POST("/notification/read-category", notificationController.MarkCategoryAsRead)
			protectedGroup.POST("/notification/read-all", notificationController.MarkAllAsRead)
		}

	}

	return r
}
