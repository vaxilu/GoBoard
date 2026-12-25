package pay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"goboard/internal/publicnet"
)

const (
	requestTimeout  = 10 * time.Second
	maxResponseSize = 1 << 20
)

// Client 访问支付平台。地址由管理员填写，只允许连接公网，防止借此访问内网服务。
type Client struct{ HTTP *http.Client }

func NewClient() *Client {
	return &Client{HTTP: &http.Client{
		Timeout: requestTimeout, Transport: publicnet.NewTransport(),
		// 请求带有密钥，不跟随跳转
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// StatusError 是支付平台返回的失败状态。
type StatusError struct {
	Status int
	Body   []byte
}

func (e *StatusError) Error() string { return fmt.Sprintf("支付平台返回状态 %d", e.Status) }

func (c *Client) do(ctx context.Context, method, address string, header http.Header, body []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("支付平台的地址不正确")
	}
	for k, v := range header {
		req.Header[k] = v
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		// url.Error 包含完整地址，其中可能有密钥
		if e, ok := errors.AsType[*url.Error](err); ok {
			err = e.Err
		}
		return nil, fmt.Errorf("连接支付平台失败：%w", err)
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize+1))
	if err != nil {
		return nil, fmt.Errorf("读取支付平台的响应失败：%w", err)
	}
	if len(out) > maxResponseSize {
		return nil, errors.New("支付平台的响应过大")
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return out, &StatusError{resp.StatusCode, out}
	}
	return out, nil
}

// json 以 JSON 提交 in（nil 表示没有内容），把响应解码到 out。
func (c *Client) json(ctx context.Context, method, address string, header http.Header, in []byte, out any) error {
	if in != nil {
		header.Set("Content-Type", "application/json")
	}
	b, err := c.do(ctx, method, address, header, in)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, out); err != nil {
		return errors.New("支付平台的响应无法识别")
	}
	return nil
}

// form 提交表单并返回响应内容。
func (c *Client) form(ctx context.Context, address string, header http.Header, encoded string) ([]byte, error) {
	header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
	return c.do(ctx, http.MethodPost, address, header, []byte(encoded))
}

// text 接受 JSON 中的字符串或数字，各平台对同一字段的写法不一致。
type text string

func (t *text) UnmarshalJSON(b []byte) error {
	if s := string(b); s != "null" && !strings.HasPrefix(s, `"`) {
		*t = text(s)
		return nil
	}
	return json.Unmarshal(b, (*string)(t))
}
