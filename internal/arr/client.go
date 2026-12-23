package arr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

type Object map[string]any
type Client struct {
	URL, Key string
	Ready    func(context.Context) bool
	Current  func() (baseURL, apiKey string)
}
type Failure struct {
	Code      int
	Ambiguous bool
}

func (f *Failure) Error() string { return fmt.Sprintf("upstream request failed (%d)", f.Code) }
func Status(err error) int {
	var f *Failure
	if errors.As(err, &f) {
		return f.Code
	}
	return 502
}
func Unknown(err error) bool { var f *Failure; return errors.As(err, &f) && f.Ambiguous }

var client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (c Client) Call(ctx context.Context, method, path string, in, out any, timeout time.Duration) error {
	write := method != "GET"
	action := write || strings.HasPrefix(path, "/release?")
	if write && c.Ready != nil && !c.Ready(ctx) {
		return &Failure{503, false}
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var sent atomic.Bool
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { sent.Store(true) }})
	var body io.Reader
	if in != nil {
		data, e := json.Marshal(in)
		if e != nil {
			return &Failure{400, false}
		}
		body = bytes.NewReader(data)
	}
	if c.Current != nil {
		c.URL, c.Key = c.Current()
	}
	r, e := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.URL, "/")+"/api/v3"+path, body)
	if e != nil {
		return &Failure{400, false}
	}
	r.Header.Set("X-Api-Key", c.Key)
	r.Header.Set("Accept", "application/json")
	if in != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	res, e := client.Do(r)
	if e != nil {
		code := 503
		if errors.Is(e, context.DeadlineExceeded) {
			code = 504
		}
		return &Failure{code, action && sent.Load()}
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return &Failure{res.StatusCode, action && res.StatusCode >= 500}
	}
	if out == nil {
		return nil
	}
	const maxBody = 64 << 20
	data, e := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
	if e != nil || len(data) > maxBody || bytes.Equal(bytes.TrimSpace(data), []byte("null")) || json.Unmarshal(data, out) != nil {
		return &Failure{502, action}
	}
	return nil
}
func (c Client) Get(ctx context.Context, path string, timeout ...time.Duration) (Object, error) {
	var o Object
	var d time.Duration
	if len(timeout) > 0 {
		d = timeout[0]
	}
	e := c.Call(ctx, "GET", path, nil, &o, d)
	return o, e
}
func (c Client) List(ctx context.Context, path string, timeout ...time.Duration) ([]Object, error) {
	var o []Object
	var d time.Duration
	if len(timeout) > 0 {
		d = timeout[0]
	}
	e := c.Call(ctx, "GET", path, nil, &o, d)
	return o, e
}
func (o Object) String(k string) string { v, _ := o[k].(string); return v }
func (o Object) Bool(k string) bool     { v, _ := o[k].(bool); return v }
func (o Object) Int(k string) int64 {
	switch v := o[k].(type) {
	case float64:
		if float64(int64(v)) == v {
			return int64(v)
		}
	case int64:
		return v
	case int:
		return int64(v)
	}
	return 0
}
func (o Object) Obj(k string) Object {
	switch v := o[k].(type) {
	case Object:
		return v
	case map[string]any:
		return Object(v)
	}
	return nil
}
func (o Object) Rows(k string) []Object {
	a, ok := o[k].([]any)
	if !ok {
		v, _ := o[k].([]Object)
		return v
	}
	out := make([]Object, 0, len(a))
	for _, v := range a {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		out = append(out, m)
	}
	return out
}
func ID(n int64) string     { return strconv.FormatInt(n, 10) }
func Query(s string) string { return url.QueryEscape(s) }
