package database

import (
	"context"

	"cnb.cool/mliev/open/go-web/pkg/server/database/config"
	"cnb.cool/mliev/open/go-web/pkg/server/database/driver"
	"gorm.io/gorm"
)

// Open creates a connection without changing the application's database config.
func Open(cfg *config.DatabaseConfig) (*gorm.DB, error) {
	connectionConfig := *cfg
	// MariaDB shares the MySQL protocol, but keeps its own persisted driver name.
	if connectionConfig.Driver == "mariadb" {
		connectionConfig.Driver = "mysql"
	}
	return driver.DatabaseDriverManager.Make(connectionConfig.Driver, &connectionConfig)
}

// OpenAndPing creates a database connection and verifies reachability with
// PingContext so drivers that construct lazy sql.DB pools (such as PostgreSQL)
// still fail promptly when the server is unreachable at startup.
func OpenAndPing(ctx context.Context, cfg *config.DatabaseConfig) (*gorm.DB, error) {
	db, err := Open(cfg)
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	return db, nil
}
