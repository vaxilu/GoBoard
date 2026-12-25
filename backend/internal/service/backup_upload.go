package service

import (
	"context"
	"errors"
	"net"
	"net/url"
	"path"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"goboard/internal/httpx"
	"goboard/internal/publicnet"
)

// BackupSettings 是自动备份与上传到 S3 兼容存储的设置。
type BackupSettings struct {
	Enabled bool `json:"enabled"`
	// Time 是每天备份的时间，格式为 HH:MM，使用服务器的时区
	Time string `json:"time"`
	// Keep 是本地保留的份数
	Keep int32 `json:"keep"`

	UploadEnabled bool   `json:"upload_enabled"`
	Endpoint      string `json:"endpoint"`
	// Region 为空时向存储服务查询
	Region string `json:"region"`
	Bucket string `json:"bucket"`
	// Prefix 是存储中的目录
	Prefix    string `json:"prefix"`
	AccessKey string `json:"access_key"`
	SecretKey Secret `json:"secret_key"`
}

const backupTimeFormat = "15:04"

var (
	bucketPattern = regexp.MustCompile(`^(|[a-z0-9][a-z0-9._-]{1,61}[a-z0-9])$`)
	regionPattern = regexp.MustCompile(`^[A-Za-z0-9-]{0,64}$`)
	prefixPattern = regexp.MustCompile(`^(|[A-Za-z0-9_-][A-Za-z0-9_.-]*(/[A-Za-z0-9_-][A-Za-z0-9_.-]*)*)$`)
)

func (s *BackupSettings) destination() destination {
	return destination{httpx.Term("存储服务地址"), hostname(s.Endpoint), []boundSecret{{httpx.Term("访问密钥"), &s.SecretKey}}}
}

func (s *BackupSettings) normalize() error {
	at, err := time.Parse(backupTimeFormat, s.Time)
	if err != nil {
		return httpx.Invalid("备份时间格式应为 HH:MM")
	}
	s.Time = at.Format(backupTimeFormat)
	if err := inRange("保留份数", int64(s.Keep), 1, 100); err != nil {
		return err
	}
	if !normalizeOrigin(&s.Endpoint) {
		return httpx.Invalid("存储服务地址格式应为 https://域名")
	}
	s.Region, s.Bucket = strings.TrimSpace(s.Region), strings.TrimSpace(s.Bucket)
	s.Prefix = strings.Trim(strings.TrimSpace(s.Prefix), "/")
	if !regionPattern.MatchString(s.Region) {
		return httpx.Invalid("存储区域不正确")
	}
	if !bucketPattern.MatchString(s.Bucket) {
		return httpx.Invalid("存储桶名称不正确")
	}
	if len(s.Prefix) > 200 || !prefixPattern.MatchString(s.Prefix) {
		return httpx.Invalid("存储目录只能包含字母、数字、下划线、连字符、点和斜杠")
	}
	if err := normalizeText("访问密钥 ID", &s.AccessKey, 256); err != nil {
		return err
	}
	if s.UploadEnabled && (s.Endpoint == "" || s.Bucket == "" || s.AccessKey == "" || s.SecretKey == "") {
		return httpx.Invalid("开启上传前需要填写存储服务地址、存储桶和密钥")
	}
	return nil
}

// lastDue 返回不晚于 now 的最近一次备份时间，按 now 的时区计算。
func (s *BackupSettings) lastDue(now time.Time) time.Time {
	at, _ := time.Parse(backupTimeFormat, s.Time)
	due := time.Date(now.Year(), now.Month(), now.Day(), at.Hour(), at.Minute(), 0, 0, now.Location())
	if due.After(now) {
		due = time.Date(now.Year(), now.Month(), now.Day()-1, at.Hour(), at.Minute(), 0, 0, now.Location())
	}
	return due
}

func (b *Backups) upload(ctx context.Context, s BackupSettings, name string) error {
	endpoint, err := url.Parse(s.Endpoint)
	if err != nil {
		return err
	}
	client, err := minio.New(endpoint.Host, &minio.Options{
		Creds: credentials.NewStaticV4(s.AccessKey, string(s.SecretKey), ""), Secure: endpoint.Scheme == "https",
		Region: s.Region, Transport: b.transport,
	})
	if err != nil {
		return err
	}
	_, err = client.FPutObject(ctx, s.Bucket, path.Join(s.Prefix, name), b.Path(name), minio.PutObjectOptions{ContentType: "application/gzip"})
	return err
}

// uploadDetail 说明上传失败的原因，前端按这里的文字翻译；其他原因返回存储服务给出的信息。
func (*Backups) uploadDetail(err error) string {
	var dns *net.DNSError
	var network net.Error
	switch {
	case errors.Is(err, context.Canceled):
		return "上传被中断"
	case errors.Is(err, publicnet.ErrPrivate):
		return "不允许连接内网地址"
	case errors.As(err, &dns) && dns.IsNotFound:
		return "找不到存储服务的域名"
	case errors.As(err, &network) && network.Timeout():
		return "连接存储服务超时"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "存储服务拒绝连接"
	}
	switch minio.ToErrorResponse(err).Code {
	case "AccessDenied", "InvalidAccessKeyId", "SignatureDoesNotMatch":
		return "密钥不正确，或没有写入权限"
	case "NoSuchBucket":
		return "存储桶不存在"
	default:
		return err.Error()
	}
}
