package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang/protobuf/proto"
	"github.com/google/uuid"
	"github.com/pierrec/lz4/v4"

	v1 "sls_loki_proxy/v1"
)

const (
	msgKey = "msg"
)

var (
	addr = ":3500"
	loki = "http://loki:3100"
)

type Payload struct {
	Streams []*Stream `json:"streams,omitempty"`
}

type Stream struct {
	Stream map[string]string `json:"stream,omitempty"`
	Values [][2]string       `json:"values,omitempty"`
}

func send(logs *v1.LogGroup) error {
	payload := Payload{
		Streams: []*Stream{},
	}
	for _, log := range logs.Logs {
		var stream = make(map[string]string, len(log.Contents))

		for _, content := range log.Contents {
			stream[*content.Key] = *content.Value
		}
		var msg = stream[msgKey]
		delete(stream, msgKey)
		payload.Streams = append(payload.Streams, &Stream{
			Stream: stream,
			Values: [][2]string{
				{
					fmt.Sprintf("%d", time.Now().UnixNano()),
					msg,
				},
			},
		})

	}

	marshal, err := json.Marshal(&payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequest("POST", loki+"/loki/api/v1/push", bytes.NewBuffer(marshal))
	if err != nil {
		return err
	}
	req.Header.Add("Content-Type", "application/json")
	do, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer do.Body.Close()
	all, err := io.ReadAll(do.Body)
	if err != nil {
		return err
	}
	if do.StatusCode/100 != 2 {
		log.Println(do.StatusCode, string(all))
	}
	return nil
}

// 解压客户端发送的lz4压缩数据
// 适配客户端的压缩逻辑，包括对不可压缩数据的特殊处理
func decompressLZ4Data(compressedData []byte, expectedRawSize int) ([]byte, error) {
	// 检查是否为空数据
	if len(compressedData) == 0 {
		return []byte{}, nil
	}

	// 尝试使用标准lz4解压
	var decompressedBuf bytes.Buffer
	lz4Reader := lz4.NewReader(bytes.NewReader(compressedData))

	// 限制最大读取量，防止解压炸弹
	limitedReader := &io.LimitedReader{
		R: lz4Reader,
		N: int64(expectedRawSize + 1024), // 允许略大于预期大小的缓冲区
	}

	_, err := io.Copy(&decompressedBuf, limitedReader)
	if err == nil {
		// 检查解压后大小是否与预期一致
		if expectedRawSize > 0 && decompressedBuf.Len() != expectedRawSize {
			return nil, fmt.Errorf("decompressed size mismatch: got %d, expected %d",
				decompressedBuf.Len(), expectedRawSize)
		}
		return decompressedBuf.Bytes(), nil
	}

	// 如果标准解压失败，尝试处理客户端的不可压缩数据格式
	// 解析客户端copyIncompressible写入的格式
	return decompressIncompressibleFormat(compressedData)
}

// 处理客户端copyIncompressible函数写入的特殊格式
func decompressIncompressibleFormat(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return []byte{}, nil
	}

	// 解析长度头部
	di := 0
	firstByte := data[di]
	length := int(firstByte >> 4) // 高4位表示长度

	di++ // 移动到下一个字节

	// 如果高4位是0xF，表示有更多长度信息
	if length == 0xF {
		totalExtra := 0
		for di < len(data) {
			b := data[di]
			di++
			totalExtra += int(b)
			if b != 0xFF {
				break
			}
		}
		length += totalExtra
	}

	// 检查是否有足够的数据
	if di+length > len(data) {
		return nil, fmt.Errorf("invalid incompressible data format: insufficient data")
	}

	// 提取原始数据
	return data[di : di+length], nil
}
func unwrapString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
func PutLogs(context *gin.Context) {
	reqBytes, _ := io.ReadAll(context.Request.Body)
	var d v1.LogGroup
	err := proto.Unmarshal(reqBytes, &d)

	if err != nil {
		log.Println(err)
		return
	}
	err = send(&d)
	if err != nil {
		log.Println(err)
		return
	}
}

func HandleDecompress(c *gin.Context) {
	reqBody, err := io.ReadAll(c.Request.Body)
	if err != nil {
		panic(err)
		return
	}

	rawSizeStr := c.GetHeader("x-log-bodyrawsize")
	rawSize := 0
	if rawSizeStr != "" {
		rawSize, _ = strconv.Atoi(rawSizeStr)
	}

	// 解压数据
	var decompressedBody []byte
	compressType := c.GetHeader("x-log-compresstype")

	if compressType == "lz4" {
		decompressedBody, err = decompressLZ4Data(reqBody, rawSize)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"errorCode":    "DecompressFailed",
				"errorMessage": fmt.Sprintf("failed to decompress lz4 data: %v", err),
				"requestId":    uuid.NewString(),
			})
			return
		}
	} else {
		// 未压缩的数据直接使用
		decompressedBody = reqBody
	}
	c.Request.Body = io.NopCloser(bytes.NewBuffer(decompressedBody))
}
func main() {
	envLokiAddr := os.Getenv("LOKI_ADDR")
	envHttpAddr := os.Getenv("HTTP_ADDR")

	if envLokiAddr != "" {
		loki = envLokiAddr
	}
	if envHttpAddr != "" {
		addr = envHttpAddr
	}

	var app = gin.Default()
	app.Use(HandleDecompress)
	app.POST("/logstores/app", PutLogs)
	app.Run(addr)

}
