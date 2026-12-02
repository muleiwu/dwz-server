package controller

import (
	"context"
	"time"

	"cnb.cool/mliev/dwz/dwz-server/v2/app/constants"
	"cnb.cool/mliev/dwz/dwz-server/v2/app/dto"
	helperPkg "cnb.cool/mliev/dwz/dwz-server/v2/pkg/helper"
	"cnb.cool/mliev/dwz/dwz-server/v2/pkg/service/startup_retry"
	httpInterfaces "cnb.cool/mliev/open/go-web/pkg/server/http_server/interfaces"
)

const healthCheckTimeout = 3 * time.Second

type HealthController struct {
	BaseResponse
}

// GetHealth 健康检查接口
func (receiver HealthController) GetHealth(c httpInterfaces.RouterContextInterface) {
	helper := helperPkg.GetHelper()
	healthStatus := dto.HealthStatus{
		Status:    "UP",
		Timestamp: time.Now().Unix(),
		Services:  make(map[string]interface{}),
	}

	// 添加版本信息
	if helper.GetVersion() != nil {
		healthStatus.Version = &dto.VersionInfo{
			Version:   helper.GetVersion().GetVersion(),
			GitCommit: helper.GetVersion().GetGitCommit(),
			BuildTime: helper.GetVersion().GetBuildTime(),
		}
	}

	installed := helper.GetInstalled()
	isInstalled := installed != nil && installed.IsInstalled()
	healthStatus.Services["installed"] = isInstalled

	// 未安装状态下尚未配置数据库与 Redis，属于正常待初始化态，返回 200 保持容器健康以提供安装向导
	if !isInstalled {
		healthStatus.Services["database"] = dto.ServiceStatus{
			Status:  "DISABLED",
			Message: "应用未安装，等待初始化配置",
		}
		healthStatus.Services["database_driver"] = ""
		healthStatus.Services["redis"] = dto.ServiceStatus{
			Status:  "DISABLED",
			Message: "应用未安装，等待初始化配置",
		}
		var baseResponse BaseResponse
		baseResponse.Success(c, healthStatus)
		return
	}

	reqCtx := context.Background()
	if c.Request() != nil {
		reqCtx = c.Request().Context()
	}

	// 检查数据库连接
	dbStatus := receiver.checkDatabase(reqCtx)
	healthStatus.Services["database"] = dbStatus
	if cfg := helper.GetConfig(); cfg != nil {
		healthStatus.Services["database_driver"] = cfg.GetString("database.driver", "")
	}

	// 检查Redis连接
	redisStatus := receiver.checkRedis(reqCtx)
	healthStatus.Services["redis"] = redisStatus

	// 如果任何必要服务不健康，整体状态设为DOWN（忽略DISABLED状态的服务）
	if dbStatus.Status == "DOWN" || redisStatus.Status == "DOWN" {
		healthStatus.Status = "DOWN"
		var baseResponse BaseResponse
		baseResponse.ErrorWithData(c, constants.ErrCodeUnavailable, "服务不健康", healthStatus)
		return
	}

	var baseResponse BaseResponse
	baseResponse.Success(c, healthStatus)
}

// GetHealthSimple 简单健康检查接口
func (receiver HealthController) GetHealthSimple(c httpInterfaces.RouterContextInterface) {
	var baseResponse BaseResponse
	baseResponse.Success(c, map[string]any{
		"status":    "UP",
		"timestamp": time.Now().Unix(),
	})
}

// checkDatabase 检查数据库连接
func (receiver HealthController) checkDatabase(ctx context.Context) dto.ServiceStatus {
	gormDB := helperPkg.GetHelper().GetDatabase()
	if gormDB == nil {
		return dto.ServiceStatus{
			Status:  "DOWN",
			Message: "获取数据库连接失败",
		}
	}

	sqlDB, err := gormDB.DB()
	if err != nil {
		return dto.ServiceStatus{
			Status:  "DOWN",
			Message: "获取底层数据库连接失败: " + err.Error(),
		}
	}

	pingCtx, cancel := context.WithTimeout(ctx, healthCheckTimeout)
	defer cancel()
	if err := sqlDB.PingContext(pingCtx); err != nil {
		return dto.ServiceStatus{
			Status:  "DOWN",
			Message: "数据库ping失败: " + err.Error(),
		}
	}

	return dto.ServiceStatus{
		Status: "UP",
	}
}

// checkRedis 检查Redis连接
func (receiver HealthController) checkRedis(ctx context.Context) dto.ServiceStatus {
	helper := helperPkg.GetHelper()
	redisHelper := helper.GetRedis()
	if redisHelper == nil {
		if startup_retry.IsRedisRequired(helper.GetConfig()) {
			return dto.ServiceStatus{
				Status:  "DOWN",
				Message: "Redis已启用但获取连接失败",
			}
		}
		return dto.ServiceStatus{
			Status:  "DISABLED",
			Message: "禁用",
		}
	}

	pingCtx, cancel := context.WithTimeout(ctx, healthCheckTimeout)
	defer cancel()
	if err := redisHelper.Ping(pingCtx); err.Err() != nil {
		if logger := helper.GetLogger(); logger != nil {
			logger.Error(err.Err().Error())
		}
		return dto.ServiceStatus{
			Status:  "DOWN",
			Message: "Redis ping失败: " + err.Err().Error(),
		}
	}

	return dto.ServiceStatus{
		Status: "UP",
	}
}
