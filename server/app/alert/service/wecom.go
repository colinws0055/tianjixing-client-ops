package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// WeComSender 抽象企业微信群机器人发送，便于扫描流程注入测试替身。
type WeComSender interface {
	Send(ctx context.Context, webhook, content string) error
}

type httpWeComSender struct {
	client *http.Client
}

// New 创建默认企微发送器，单次请求超时固定为 10 秒。
func New() WeComSender {
	return &httpWeComSender{client: &http.Client{Timeout: 10 * time.Second}}
}

// Send 发送 markdown 卡片。HTTP 非 200、响应 JSON 无效或企微 errcode 非 0 均视为失败。
func (s *httpWeComSender) Send(ctx context.Context, webhook, content string) error {
	body, err := json.Marshal(map[string]interface{}{
		"msgtype": "markdown",
		"markdown": map[string]string{
			"content": content,
		},
	})
	if err != nil {
		return fmt.Errorf("编码企微请求: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhook, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("创建企微请求: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("请求企微 webhook: %w", err)
	}
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("读取企微响应: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("企微 webhook HTTP 状态码 %d", resp.StatusCode)
	}
	var result struct {
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if err := json.Unmarshal(responseBody, &result); err != nil {
		return fmt.Errorf("解析企微响应: %w", err)
	}
	if result.ErrCode != 0 {
		return fmt.Errorf("企微返回错误 %d: %s", result.ErrCode, result.ErrMsg)
	}
	return nil
}
