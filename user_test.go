package main

import (
	"log"
	"testing"
	"time"

	sls "github.com/aliyun/aliyun-log-go-sdk"
)

type options struct {
	accessKey     string
	accessSecret  string
	endpoint      string
	project       string
	logstore      string
	securityToken string
}

// Logger see more detail https://github.com/aliyun/aliyun-log-go-sdk
type Logger interface {
	log.Logger

	GetClient() sls.ClientInterface
	Close() error
}
type Option func(alc *options)

func defaultOptions() *options {
	return &options{
		project:  "",
		logstore: "app",
	}
}

type aliyunLog struct {
	client sls.ClientInterface
	opts   *options
}

func WithEndpoint(endpoint string) Option {
	return func(alc *options) {
		alc.endpoint = endpoint
	}
}

func WithProject(project string) Option {
	return func(alc *options) {
		alc.project = project
	}
}

func WithLogstore(logstore string) Option {
	return func(alc *options) {
		alc.logstore = logstore
	}
}

func WithAccessKey(ak string) Option {
	return func(alc *options) {
		alc.accessKey = ak
	}
}

func WithAccessSecret(as string) Option {
	return func(alc *options) {
		alc.accessSecret = as
	}
}

func WithSecurityToken(st string) Option {
	return func(alc *options) {
		alc.securityToken = st
	}
}

// NewAliyunLog new aliyun logger with options.
func NewAliyunLog(options ...Option) *aliyunLog {
	opts := defaultOptions()
	for _, o := range options {
		o(opts)
	}

	provider := sls.NewStaticCredentialsProvider(opts.accessKey, opts.accessSecret, opts.securityToken)
	client := sls.CreateNormalInterfaceV2(opts.endpoint, provider)

	return &aliyunLog{
		opts:   opts,
		client: client,
	}
}
func toPointer[T any](x T) *T {
	return &x
}
func TestName(t *testing.T) {
	log := NewAliyunLog(
		WithEndpoint("localhost:3500"),
		WithAccessSecret("foo"),
		WithAccessKey("bar"),
	)

	log1 := &sls.Log{
		Time: toPointer(uint32(time.Now().Unix())),
		Contents: []*sls.LogContent{
			{
				Key:   toPointer("service-name"),
				Value: toPointer("user-service"),
			},
			{
				Key:   toPointer("level"),
				Value: toPointer("info"),
			},
			{
				Key:   toPointer("msg"),
				Value: toPointer("Helloworld"),
			},
		},
	}
	log2 := &sls.Log{
		Time: toPointer(uint32(time.Now().Unix())),
		Contents: []*sls.LogContent{
			{
				Key:   toPointer("service-name"),
				Value: toPointer("user-service"),
			},
			{
				Key:   toPointer("level"),
				Value: toPointer("error"),
			},
			{
				Key:   toPointer("msg"),
				Value: toPointer("user not exist, id = 1"),
			},
		},
	}
	err := log.client.PutLogs(log.opts.project, log.opts.logstore, &sls.LogGroup{
		Logs: []*sls.Log{
			log1,
			log2,
		},
	})
	if err != nil {
		panic(err)
	}

}
