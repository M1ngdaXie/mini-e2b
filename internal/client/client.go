package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/M1ngdaXie/mini-e2b/internal/api"
)

const ()

type Client struct {
	baseUrl string
	http    *http.Client
}

func New(baseUrl string) *Client {
	return &Client{
		baseUrl: baseUrl,
		http:    &http.Client{},
	}
}
func (c *Client) do(req *http.Request) (*http.Response, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("unexpected status %d: %s", resp.StatusCode, string(body))
	}
	return resp, nil
}
func (c *Client) Create(ctx context.Context, ttl int) (string, error) {
	b, err := json.Marshal(api.CreateVmReq{
		TTL: ttl,
	})
	if err != nil {
		return "", fmt.Errorf("error marshal json: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseUrl+"/vms", bytes.NewReader(b))
	if err != nil {
		return "", fmt.Errorf("error making request : %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.do(req)
	if err != nil {
		return "", fmt.Errorf("error receving response : %w", err)
	}
	defer resp.Body.Close()
	var out api.CreateResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("decode create response: %w", err)
	}

	return out.Id, nil
}
func (c *Client) List(ctx context.Context) ([]api.ListResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseUrl+"/vms", nil)
	if err != nil {
		return nil, fmt.Errorf("error making request : %w", err)
	}
	resp, err := c.do(req)
	if err != nil {
		return nil, fmt.Errorf("error receving response : %w", err)
	}
	defer resp.Body.Close()
	var out []api.ListResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("decode list response: %w", err)
	}
	return out, nil
}
func (c *Client) Delete(ctx context.Context, id string) error {
	delurl := "/vms/" + id
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.baseUrl+delurl, nil)
	if err != nil {
		return fmt.Errorf("error delete request : %w", err)
	}
	resp, err := c.do(req)
	if err != nil {
		return fmt.Errorf("delete response : %w", err)
	}
	defer resp.Body.Close()
	return nil
}
func (c *Client) Resolve(ctx context.Context, prefix string) (string, error) {
	if prefix == "" {
		return "", errors.New("prefix can't be empty")
	}
	candidates, err := c.List(ctx)
	if err != nil {
		return "", fmt.Errorf("listing sandbox : %w", err)
	}
	list := []string{}
	for _, candidate := range candidates {
		if strings.HasPrefix(candidate.Id, prefix) {
			list = append(list, candidate.Id)
		}
	}
	n := len(list)
	if n == 0 {
		return "", fmt.Errorf("no sandbox matches %s", prefix)
	} else if n == 1 {
		return list[0], nil
	} else if n > 1 {
		multi := fmt.Sprintf("%s is ambiguous there are ids like %s", prefix, strings.Join(list, ", "))
		return "", errors.New(multi)
	}
	return "", nil
}
