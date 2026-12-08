package health

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	amqp "github.com/rabbitmq/amqp091-go"
)

var ErrNotConfigured = errors.New("dependency not configured")

type Status string

const (
	StatusOK            Status = "ok"
	StatusUnavailable   Status = "unavailable"
	StatusNotConfigured Status = "not configured"
)

type Checker interface {
	Name() string
	Check(ctx context.Context) error
}

type Report struct {
	OK     bool
	Checks map[string]string
	Errors map[string]error
}

func CheckAll(ctx context.Context, checkers []Checker) Report {
	report := Report{
		OK:     true,
		Checks: make(map[string]string, len(checkers)),
		Errors: make(map[string]error, len(checkers)),
	}
	if len(checkers) == 0 {
		return report
	}

	type result struct {
		name   string
		status Status
		err    error
	}

	results := make(chan result, len(checkers))
	var waitGroup sync.WaitGroup

	for _, checker := range checkers {
		if checker == nil {
			continue
		}

		waitGroup.Add(1)
		go func(checker Checker) {
			defer waitGroup.Done()

			err := checker.Check(ctx)
			status := StatusOK
			switch {
			case err == nil:
			case errors.Is(err, ErrNotConfigured):
				status = StatusNotConfigured
			default:
				status = StatusUnavailable
			}

			results <- result{name: checker.Name(), status: status, err: err}
		}(checker)
	}

	waitGroup.Wait()
	close(results)

	for result := range results {
		report.Checks[result.name] = string(result.status)
		report.Errors[result.name] = result.err
		if result.status != StatusOK {
			report.OK = false
		}
	}

	return report
}

type DBChecker struct {
	pool *pgxpool.Pool
}

func NewDB(pool *pgxpool.Pool) *DBChecker {
	return &DBChecker{pool: pool}
}

func (c *DBChecker) Name() string {
	return "database"
}

func (c *DBChecker) Check(ctx context.Context) error {
	if c.pool == nil {
		return ErrNotConfigured
	}
	if err := c.pool.Ping(ctx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}
	return nil
}

type AMQPChecker struct {
	url string
}

func NewAMQP(rawURL string) *AMQPChecker {
	return &AMQPChecker{url: strings.TrimSpace(rawURL)}
}

func (c *AMQPChecker) Name() string {
	return "queue"
}

func (c *AMQPChecker) Check(ctx context.Context) error {
	if c.url == "" {
		return ErrNotConfigured
	}

	dialer := &net.Dialer{Timeout: 2 * time.Second}
	conn, err := amqp.DialConfig(c.url, amqp.Config{
		Dial: func(network, addr string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, addr)
		},
	})
	if err != nil {
		return fmt.Errorf("connect rabbitmq: %w", err)
	}
	defer func() {
		_ = conn.Close()
	}()

	channel, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("open rabbitmq channel: %w", err)
	}
	defer func() {
		_ = channel.Close()
	}()

	return nil
}

type S3Checker struct {
	client *minio.Client
	bucket string
}

func NewS3(endpoint, bucket, region, accessKey, secretKey string) (*S3Checker, error) {
	endpoint = strings.TrimSpace(endpoint)
	bucket = strings.TrimSpace(bucket)
	accessKey = strings.TrimSpace(accessKey)
	secretKey = strings.TrimSpace(secretKey)

	if endpoint == "" || bucket == "" || accessKey == "" || secretKey == "" {
		return &S3Checker{}, nil
	}

	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("parse S3_ENDPOINT: %w", err)
	}
	if parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, fmt.Errorf("S3_ENDPOINT must be an http or https URL")
	}

	client, err := minio.New(parsed.Host, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: parsed.Scheme == "https",
		Region: strings.TrimSpace(region),
	})
	if err != nil {
		return nil, fmt.Errorf("create S3 client: %w", err)
	}

	return &S3Checker{client: client, bucket: bucket}, nil
}

func (c *S3Checker) Name() string {
	return "storage"
}

func (c *S3Checker) Check(ctx context.Context) error {
	if c.client == nil {
		return ErrNotConfigured
	}

	exists, err := c.client.BucketExists(ctx, c.bucket)
	if err != nil {
		return fmt.Errorf("check S3 bucket: %w", err)
	}
	if !exists {
		return fmt.Errorf("S3 bucket %q does not exist", c.bucket)
	}
	return nil
}
