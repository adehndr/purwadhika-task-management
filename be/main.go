package main

import (
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/go-redis/redis/v8"
	"github.com/golang-jwt/jwt/v5"
	"github.com/spf13/viper"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/net/context"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var (
	db            *gorm.DB
	rdb           *redis.Client
	ctx           = context.Background()
	jwtKey        []byte
	jwtRefreshKey []byte
	validate      = validator.New()
	logger        *zap.Logger
)

const ( // JWT token expiration durations
	AccessTokenDuration  = 15 * time.Minute
	RefreshTokenDuration = 7 * 24 * time.Hour // 7 days
)

// User model
type User struct {
	ID       uint   `gorm:"primaryKey"`
	Username string `gorm:"uniqueIndex"`
	Email    string `gorm:"uniqueIndex"`
	Password string
}

// Task model
type Task struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Title       string    `gorm:"size:255" json:"title" validate:"required,max=255"`
	Description string    `gorm:"type:text" json:"description"`
	Status      string    `gorm:"size:15" json:"status" validate:"required,max=15"`
	CreatedAt   time.Time `json:"created_at"`
	CreatedBy   string    `gorm:"size:30" json:"created_by" validate:"required,max=30"`
	ModifiedAt  time.Time `json:"modified_at"`
	ModifiedBy  string    `gorm:"size:30" json:"modified_by" validate:"max=30"`
}

// JWT Claims
type Claims struct {
	Username string `json:"username"`
	jwt.RegisteredClaims
}

func initConfig() {
	viper.SetConfigFile(".env")
	if err := viper.ReadInConfig(); err != nil {
		log.Fatalf("Error reading .env file: %v", err)
	}
}

func initLogger() {
	var err error
	logger, err = zap.NewProduction()
	if err != nil {
		log.Fatalf("Failed to initialize zap logger: %v", err)
	}
}

func initDB() {
	dsn := viper.GetString("POSTGRES_DSN")
	var err error
	db, err = gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	// Auto migrate User and Task table
	if err := db.AutoMigrate(&User{}, &Task{}); err != nil {
		log.Fatalf("Failed to migrate database: %v", err)
	}
}

func initRedis() {
	rdb = redis.NewClient(&redis.Options{
		Addr:     viper.GetString("REDIS_ADDR"),
		Password: viper.GetString("REDIS_PASSWORD"),
		DB:       viper.GetInt("REDIS_DB"),
	})
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Fatalf("Failed to connect to Redis: %v", err)
	}
}

func main() {
	initConfig()
	initLogger()
	defer logger.Sync()
	initDB()
	initRedis()
	jwtKey = []byte(viper.GetString("JWT_SECRET"))
	jwtRefreshKey = []byte(viper.GetString("JWT_REFRESH_SECRET"))

	r := gin.Default()
	r.Use(cors.New(cors.Config{
		AllowOrigins:     []string{"http://localhost:3000"}, // your frontend origin
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * 60 * 60},
	),
	)

	api := r.Group("/api")
	api.POST("/register", registerHandler)
	api.POST("/login", loginHandler)
	api.POST("/refresh", refreshHandler)
	api.POST("/logout", logoutHandler)

	auth := api.Group("/auth")
	auth.Use(authMiddleware())
	auth.GET("/profile", profileHandler)
	auth.GET("/tasks", getTasksHandler)
	auth.GET("/tasks/:id", getTaskDetailHandler)
	auth.POST("/tasks", createTaskHandler)
	auth.PUT("/tasks/:id", updateTaskStatusHandler)

	port := viper.GetString("PORT")
	if port == "" {
		port = "8080"
	}
	logger.Info("Starting server", zap.String("port", port))
	r.Run(":" + port)
}

// Handler for login
func loginHandler(c *gin.Context) {
	logger.Info("Login attempt")
	var req struct {
		Email    string `json:"email" validate:"required,email"`
		Password string `json:"password" validate:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.Warn("Invalid login request", zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}
	if err := validate.Struct(&req); err != nil {
		logger.Warn("Login validation failed", zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Validation failed", "details": err.Error()})
		return
	}
	var user User
	if err := db.Where("email = ?", req.Email).First(&user).Error; err != nil {
		logger.Warn("Login failed: user not found", zap.String("email", req.Email))
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid credentials"})
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
		logger.Warn("Login failed: password mismatch", zap.String("email", req.Email))
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid credentials"})
		return
	}
	accessToken, err := generateToken(user.Username, jwtKey, AccessTokenDuration)
	if err != nil {
		logger.Error("Failed to generate access token", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate token"})
		return
	}
	refreshToken, err := generateToken(user.Username, jwtRefreshKey, RefreshTokenDuration)
	if err != nil {
		logger.Error("Failed to generate refresh token", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate refresh token"})
		return
	}
	if err := rdb.Set(ctx, fmt.Sprintf("refresh_%s", user.Username), refreshToken, RefreshTokenDuration).Err(); err != nil {
		logger.Error("Failed to store refresh token", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to store refresh token"})
		return
	}
	logger.Info("Login successful", zap.String("email", req.Email))
	c.JSON(http.StatusOK, gin.H{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
	})
}

// Handler for registration
func registerHandler(c *gin.Context) {
	logger.Info("Registration attempt")
	var req struct {
		Username string `json:"username" validate:"required"`
		Email    string `json:"email" validate:"required,email"`
		Password string `json:"password" validate:"required,min=6"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.Warn("Invalid registration request", zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}
	if err := validate.Struct(&req); err != nil {
		logger.Warn("Registration validation failed", zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Validation failed", "details": err.Error()})
		return
	}
	// Email format validation (redundant, but keeps custom error message)
	emailRegex := regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)
	if !emailRegex.MatchString(req.Email) {
		logger.Warn("Invalid email format", zap.String("email", req.Email))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid email format"})
		return
	}
	// Password must be at least 6 characters, contain at least one number and one special character, and not contain whitespace
	numberRegex := regexp.MustCompile(`[0-9]`)
	specialCharRegex := regexp.MustCompile(`[!@#\$%\^&\*\(\)_\+\-=\[\]\{\};':"\\|,.<>\/?]`)
	if len(req.Password) < 6 ||
		!numberRegex.MatchString(req.Password) ||
		!specialCharRegex.MatchString(req.Password) ||
		strings.ContainsAny(req.Password, " \t\n\r") {
		logger.Warn("Password validation failed", zap.String("username", req.Username))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Password must be at least 6 characters, contain at least one number, one special character, and no whitespace"})
		return
	}
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		logger.Error("Failed to hash password", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to hash password"})
		return
	}
	user := User{
		Username: req.Username,
		Email:    req.Email,
		Password: string(hashedPassword),
	}
	if err := db.Create(&user).Error; err != nil {
		logger.Warn("Failed to register user", zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Failed to register user"})
		return
	}
	logger.Info("Registration successful", zap.String("email", req.Email))
	c.JSON(http.StatusOK, gin.H{"message": "Registration successful"})
}

// Handler for refresh token
func refreshHandler(c *gin.Context) {
	logger.Info("Refresh token attempt")
	var req struct {
		RefreshToken string `json:"refresh_token" validate:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.Warn("Invalid refresh request", zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}
	if err := validate.Struct(&req); err != nil {
		logger.Warn("Refresh validation failed", zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Validation failed", "details": err.Error()})
		return
	}
	claims, err := parseToken(req.RefreshToken, jwtRefreshKey)
	if err != nil {
		logger.Warn("Invalid refresh token", zap.Error(err))
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid refresh token"})
		return
	}
	val, err := rdb.Get(ctx, fmt.Sprintf("refresh_%s", claims.Username)).Result()
	if err != nil || val != req.RefreshToken {
		logger.Warn("Refresh token not found in Redis", zap.String("username", claims.Username))
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Refresh token not found"})
		return
	}
	accessToken, err := generateToken(claims.Username, jwtKey, 15*time.Minute)
	if err != nil {
		logger.Error("Failed to generate access token", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate token"})
		return
	}
	logger.Info("Refresh token successful", zap.String("username", claims.Username))
	c.JSON(http.StatusOK, gin.H{
		"access_token": accessToken,
	})
}

func logoutHandler(c *gin.Context) {
	logger.Info("Logout attempt")
	var req struct {
		RefreshToken string `json:"refresh_token" validate:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.Warn("Invalid logout request", zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}
	if err := validate.Struct(&req); err != nil {
		logger.Warn("Logout validation failed", zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Validation failed", "details": err.Error()})
		return
	}
	claims, err := parseToken(req.RefreshToken, jwtRefreshKey)
	if err != nil {
		logger.Warn("Invalid refresh token for logout", zap.Error(err))
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid refresh token"})
		return
	}
	redisKey := fmt.Sprintf("refresh_%s", claims.Username)
	if err := rdb.Del(ctx, redisKey).Err(); err != nil {
		logger.Error("Failed to invalidate refresh token", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to invalidate refresh token"})
		return
	}
	logger.Info("Logout successful", zap.String("username", claims.Username))
	c.JSON(http.StatusOK, gin.H{"message": "Logged out successfully"})
}

// Endpoint: fetch all tasks with pagination
func getTasksHandler(c *gin.Context) {
	logger.Info("Fetching tasks")
	var tasks []Task
	page := 1
	limit := 10
	if p := c.Query("page"); p != "" {
		fmt.Sscanf(p, "%d", &page)
	}
	if l := c.Query("limit"); l != "" {
		fmt.Sscanf(l, "%d", &limit)
	}
	offset := (page - 1) * limit
	// Only select wanted columns
	result := db.Select("id", "title", "description", "status", "created_at", "created_by", "modified_at", "modified_by").
		Limit(limit).Offset(offset).Order("id desc").Find(&tasks)
	if result.Error != nil {
		logger.Error("Failed to fetch tasks", zap.Error(result.Error))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch tasks"})
		return
	}
	logger.Info("Tasks fetched", zap.Int("page", page), zap.Int("limit", limit), zap.Int64("total", result.RowsAffected))
	c.JSON(http.StatusOK, gin.H{"tasks": tasks, "page": page, "limit": limit, "total": result.RowsAffected})
}

// Endpoint: get task detail by id
func getTaskDetailHandler(c *gin.Context) {
	id := c.Param("id")
	logger.Info("Fetching task detail", zap.String("id", id))
	var task Task
	// Only select wanted columns
	if err := db.Select("id", "title", "description", "status", "created_at", "created_by", "modified_at", "modified_by").
		First(&task, id).Error; err != nil {
		logger.Warn("Task not found", zap.String("id", id))
		c.JSON(http.StatusNotFound, gin.H{"error": "Task not found"})
		return
	}
	logger.Info("Task detail fetched", zap.String("id", id))
	c.JSON(http.StatusOK, task)
}

// Endpoint: create a new task
func createTaskHandler(c *gin.Context) {
	logger.Info("Create task attempt")
	var req Task
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.Warn("Invalid create task request", zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}
	if err := validate.Struct(&req); err != nil {
		logger.Warn("Create task validation failed", zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Validation failed", "details": err.Error()})
		return
	}
	req.CreatedAt = time.Now()
	req.ModifiedAt = time.Now()
	req.ModifiedBy = req.CreatedBy
	if err := db.Create(&req).Error; err != nil {
		logger.Error("Failed to create task", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create task"})
		return
	}
	logger.Info("Task created", zap.String("title", req.Title))
	c.JSON(http.StatusOK, gin.H{"message": "Task created", "task": req})
}

// Endpoint: update status column, requires email, updates modified_by and modified_at
func updateTaskStatusHandler(c *gin.Context) {
	id := c.Param("id")
	logger.Info("Update task status attempt", zap.String("id", id))
	var req struct {
		Status string `json:"status" validate:"required,max=15"`
		Email  string `json:"email" validate:"required,email"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.Warn("Invalid update status request", zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}
	if err := validate.Struct(&req); err != nil {
		logger.Warn("Update status validation failed", zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Validation failed", "details": err.Error()})
		return
	}
	var task Task
	if err := db.First(&task, id).Error; err != nil {
		logger.Warn("Task not found for update", zap.String("id", id))
		c.JSON(http.StatusNotFound, gin.H{"error": "Task not found"})
		return
	}
	task.Status = req.Status
	task.ModifiedAt = time.Now()
	task.ModifiedBy = req.Email
	if err := db.Save(&task).Error; err != nil {
		logger.Error("Failed to update task status", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update task status"})
		return
	}
	logger.Info("Task status updated", zap.String("id", id), zap.String("status", req.Status))
	c.JSON(http.StatusOK, gin.H{"message": "Task status updated", "task": task})
}

// Middleware for JWT authentication
func authMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" || len(authHeader) < 7 || authHeader[:7] != "Bearer " {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Missing or invalid Authorization header"})
			return
		}
		tokenStr := authHeader[7:]
		claims, err := parseToken(tokenStr, jwtKey)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Invalid token"})
			return
		}
		c.Set("username", claims.Username)
		c.Next()
	}
}

// Handler for profile
func profileHandler(c *gin.Context) {
	username, _ := c.Get("username")
	c.JSON(http.StatusOK, gin.H{"username": username})
}

// Generate JWT token
func generateToken(username string, key []byte, duration time.Duration) (string, error) {
	claims := &Claims{
		Username: username,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(duration)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(key)
}

// Parse JWT token
func parseToken(tokenStr string, key []byte) (*Claims, error) {
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(tokenStr, claims, func(token *jwt.Token) (interface{}, error) {
		return key, nil
	})
	if err != nil || !token.Valid {
		return nil, err
	}
	return claims, nil
}
