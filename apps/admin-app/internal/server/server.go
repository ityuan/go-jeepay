package server

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/ityuan/go-jeepay/apps/admin-app/internal/api"
	"github.com/ityuan/go-jeepay/apps/admin-app/internal/iam/auth"
	"github.com/ityuan/go-jeepay/apps/admin-app/internal/iam/management"
	"github.com/ityuan/go-jeepay/apps/admin-app/internal/iam/repository"
	"github.com/ityuan/go-jeepay/pkg/database"
	"github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/rest"
)

type config struct {
	MySQLDSN          string
	RedisAddr         string
	RedisPassword     string
	ManagerRedisDB    int
	MerchantRedisDB   int
	ManagerJWTSecret  string
	MerchantJWTSecret string
	ManagerHTTPPort   int
	MerchantHTTPPort  int
}

func Run() error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	migrationConnectContext, migrationConnectCancel := context.WithTimeout(context.Background(), 10*time.Second)
	migrationDB, err := database.OpenMySQL(migrationConnectContext, cfg.MySQLDSN, database.MySQLPoolConfig{
		MaxOpenConns:    1,
		MaxIdleConns:    1,
		MultiStatements: true,
	})
	migrationConnectCancel()
	if err != nil {
		return err
	}
	migrationContext, migrationCancel := context.WithTimeout(context.Background(), 3*time.Minute)
	migrationErr := database.RunAdminMigrations(migrationContext, migrationDB)
	migrationCancel()
	_ = migrationDB.Close()
	if migrationErr != nil {
		return fmt.Errorf("执行 admin-app 数据库迁移失败：%w", migrationErr)
	}

	dbContext, dbCancel := context.WithTimeout(context.Background(), 10*time.Second)
	db, err := database.OpenMySQL(dbContext, cfg.MySQLDSN, database.MySQLPoolConfig{
		MaxOpenConns:    30,
		MaxIdleConns:    10,
		ConnMaxLifetime: 30 * time.Minute,
		ConnMaxIdleTime: 5 * time.Minute,
	})
	dbCancel()
	if err != nil {
		return err
	}
	defer db.Close()

	managerRedis := redis.NewClient(&redis.Options{
		Addr: cfg.RedisAddr, Password: cfg.RedisPassword, DB: cfg.ManagerRedisDB,
	})
	defer managerRedis.Close()
	merchantRedis := redis.NewClient(&redis.Options{
		Addr: cfg.RedisAddr, Password: cfg.RedisPassword, DB: cfg.MerchantRedisDB,
	})
	defer merchantRedis.Close()

	redisContext, redisCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer redisCancel()
	if err := managerRedis.Ping(redisContext).Err(); err != nil {
		return fmt.Errorf("连接运营平台 Redis 失败：%w", err)
	}
	if err := merchantRedis.Ping(redisContext).Err(); err != nil {
		return fmt.Errorf("连接商户平台 Redis 失败：%w", err)
	}

	repo := repository.NewMySQLRepository(db)
	managerService, err := auth.NewService(repo, auth.NewRedisCache(managerRedis), auth.Config{
		SystemType: auth.SystemManager, JWTSecret: cfg.ManagerJWTSecret,
	})
	if err != nil {
		return err
	}
	merchantService, err := auth.NewService(repo, auth.NewRedisCache(merchantRedis), auth.Config{
		SystemType: auth.SystemMerchant, JWTSecret: cfg.MerchantJWTSecret,
	})
	if err != nil {
		return err
	}
	managerManagement, err := management.NewService(repo, auth.SystemManager)
	if err != nil {
		return err
	}
	merchantManagement, err := management.NewService(repo, auth.SystemMerchant)
	if err != nil {
		return err
	}

	managerServer, err := newHTTPServer("admin-manager", cfg.ManagerHTTPPort, managerService, managerManagement, db, managerRedis)
	if err != nil {
		return err
	}
	merchantServer, err := newHTTPServer("admin-merchant", cfg.MerchantHTTPPort, merchantService, merchantManagement, db, merchantRedis)
	if err != nil {
		managerServer.Stop()
		return err
	}

	slog.Info("admin-app 已启动",
		"manager_http_port", cfg.ManagerHTTPPort,
		"merchant_http_port", cfg.MerchantHTTPPort,
		"manager_redis_db", cfg.ManagerRedisDB,
		"merchant_redis_db", cfg.MerchantRedisDB,
	)
	go managerServer.Start()
	go merchantServer.Start()

	signalContext, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	<-signalContext.Done()
	managerServer.Stop()
	merchantServer.Stop()
	return nil
}

func newHTTPServer(name string, port int, service *auth.Service, managementService *management.Service, db *sql.DB, cache *redis.Client) (*rest.Server, error) {
	server, err := rest.NewServer(rest.RestConf{
		Host: "0.0.0.0",
		Port: port,
	})
	if err != nil {
		return nil, fmt.Errorf("创建 %s HTTP 服务失败：%w", name, err)
	}
	handler := api.NewHandler(service, managementService)
	server.AddRoutes(handler.Routes())
	server.AddRoutes([]rest.Route{
		{Method: http.MethodGet, Path: "/healthz", Handler: func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_, _ = w.Write([]byte(`{"service":"` + name + `","status":"ok"}`))
		}},
		{Method: http.MethodGet, Path: "/readyz", Handler: func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			if err := db.PingContext(ctx); err != nil {
				http.Error(w, "MySQL not ready", http.StatusServiceUnavailable)
				return
			}
			if err := cache.Ping(ctx).Err(); err != nil {
				http.Error(w, "Redis not ready", http.StatusServiceUnavailable)
				return
			}
			// 本应用直接兼容原 Jeepay 数据表；只检查表结构，不要求表内已有用户数据。
			for _, table := range []string{"t_sys_user", "t_sys_user_auth", "t_sys_user_role_rela", "t_sys_role_ent_rela", "t_sys_entitlement", "t_mch_info"} {
				rows, err := db.QueryContext(ctx, "SELECT 1 FROM "+table+" LIMIT 0")
				if err != nil {
					http.Error(w, "Legacy Jeepay schema not ready", http.StatusServiceUnavailable)
					return
				}
				_ = rows.Close()
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_, _ = w.Write([]byte(`{"service":"` + name + `","status":"ready"}`))
		}},
	})
	return server, nil
}

func loadConfig() (config, error) {
	cfg := config{
		MySQLDSN:          os.Getenv("MYSQL_DSN"),
		RedisAddr:         os.Getenv("REDIS_ADDR"),
		RedisPassword:     os.Getenv("REDIS_PASSWORD"),
		ManagerRedisDB:    envInt("REDIS_DB_MANAGER", 1),
		MerchantRedisDB:   envInt("REDIS_DB_MERCHANT", 2),
		ManagerJWTSecret:  os.Getenv("JWT_SECRET_MANAGER"),
		MerchantJWTSecret: os.Getenv("JWT_SECRET_MERCHANT"),
		ManagerHTTPPort:   envInt("HTTP_PORT_MANAGER", envInt("HTTP_PORT", 9217)),
		MerchantHTTPPort:  envInt("HTTP_PORT_MERCHANT", 9218),
	}
	if cfg.MySQLDSN == "" {
		return config{}, errors.New("必须配置 MYSQL_DSN")
	}
	if cfg.RedisAddr == "" {
		return config{}, errors.New("必须配置 REDIS_ADDR")
	}
	if len(cfg.ManagerJWTSecret) < 32 || len(cfg.MerchantJWTSecret) < 32 {
		return config{}, errors.New("JWT_SECRET_MANAGER 和 JWT_SECRET_MERCHANT 长度必须至少为 32 字节")
	}
	if cfg.ManagerJWTSecret == cfg.MerchantJWTSecret {
		return config{}, errors.New("运营平台和商户平台必须使用不同的 JWT 密钥")
	}
	if cfg.ManagerHTTPPort < 1 || cfg.ManagerHTTPPort > 65535 ||
		cfg.MerchantHTTPPort < 1 || cfg.MerchantHTTPPort > 65535 ||
		cfg.ManagerHTTPPort == cfg.MerchantHTTPPort {
		return config{}, errors.New("运营平台和商户平台 HTTP 端口配置无效")
	}
	return cfg, nil
}

func envInt(name string, fallback int) int {
	value := os.Getenv(name)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}
