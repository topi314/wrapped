package db

import (
	"context"
	"embed"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/topi314/gomigrate"
	"github.com/topi314/gomigrate/drivers/postgres"

	"github.com/topi314/wrapped/internal/db/dbsqlc"
)

//go:embed migrations/*.sql
var migrations embed.FS

// migrationLockID is the postgres advisory lock key held while migrating. It is an int64, since it doesn't fit an
// int on 32-bit builds like arm/v7.
const migrationLockID int64 = 7_314_927_261

type Config struct {
	Host     string `toml:"host"`
	Port     int    `toml:"port"`
	Username string `toml:"username"`
	Password string `toml:"password"`
	Database string `toml:"database"`
	SSLMode  string `toml:"ssl_mode"`
}

func (c Config) String() string {
	return fmt.Sprintf("\n   Host: %s\n   Port: %d\n   Username: %s\n   Password: %s\n   Database: %s\n   SSLMode: %s",
		c.Host,
		c.Port,
		c.Username,
		strings.Repeat("*", len(c.Password)),
		c.Database,
		c.SSLMode,
	)
}

func (c Config) PostgresDataSourceName() string {
	return fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		c.Host,
		c.Port,
		c.Username,
		c.Password,
		c.Database,
		c.SSLMode,
	)
}

func New(cfg Config) (*DB, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	poolCfg, err := pgxpool.ParseConfig(cfg.PostgresDataSourceName())
	if err != nil {
		return nil, err
	}
	poolCfg.ConnConfig.Tracer = otelpgx.NewTracer()
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}
	if err = pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}
	if err = migrate(ctx, cfg.PostgresDataSourceName()); err != nil {
		pool.Close()
		return nil, err
	}

	return &DB{
		pool:    pool,
		Queries: dbsqlc.New(pool),
	}, nil
}

func migrate(ctx context.Context, dsn string) error {
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return err
	}
	// Migrations are scripts with several statements.
	cfg.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	sqlDB := stdlib.OpenDB(*cfg)
	defer sqlDB.Close()

	// During a deploy two versions may start at once. The lock lets one migrate while the other waits, since gomigrate
	// doesn't lock by itself. It belongs to the connection, so everything runs on one.
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		return fmt.Errorf("failed to get migration connection: %w", err)
	}
	defer conn.Close()
	if _, err = conn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", migrationLockID); err != nil {
		return fmt.Errorf("failed to lock migrations: %w", err)
	}
	defer func() {
		_, _ = conn.ExecContext(context.Background(), "SELECT pg_advisory_unlock($1)", migrationLockID)
	}()

	if err = gomigrate.Migrate(ctx, conn, postgres.New, migrations,
		gomigrate.WithDirectory("migrations"),
		gomigrate.WithLogger(slog.Default()),
	); err != nil {
		return fmt.Errorf("failed to migrate database: %w", err)
	}
	return nil
}

type DB struct {
	pool *pgxpool.Pool
	*dbsqlc.Queries
}

func (d *DB) Close() error {
	d.pool.Close()
	return nil
}

// InTx runs change in a transaction. Its changes are kept when it returns no error.
func (d *DB) InTx(ctx context.Context, change func(q *dbsqlc.Queries) error) error {
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		return change(d.Queries.WithTx(tx))
	})
}
