package routes

import (
	"github.com/labstack/echo/v4"
	"traceline/controllers"
	"traceline/internal/middleware"
)

// RegisterAuthRoutes binds the authentication endpoints to an Echo group and attaches required middleware.
func RegisterAuthRoutes(g *echo.Group, authCtrl *controllers.AuthController, tokenValidator middleware.TokenValidator) {
	g.POST("/register", authCtrl.Register)
	g.POST("/login", authCtrl.Login)
	g.POST("/forgot-password", authCtrl.ForgotPassword)
	g.POST("/reset-password", authCtrl.ResetPassword)
	g.POST("/refresh", authCtrl.RefreshToken)
	g.POST("/logout", authCtrl.Logout)
	g.GET("/providers", authCtrl.GetProviders)
	g.POST("/oauth/:provider", authCtrl.OAuthLogin)
	g.GET("/oauth/:provider", authCtrl.OAuthAuthorize)
	g.GET("/oauth/:provider/callback", authCtrl.OAuthCallback)
	g.GET("/me", authCtrl.Me, middleware.AuthMiddleware(tokenValidator))
	g.POST("/avatar", authCtrl.UploadAvatar, middleware.AuthMiddleware(tokenValidator))
	g.DELETE("/avatar", authCtrl.DeleteAvatar, middleware.AuthMiddleware(tokenValidator))
}
