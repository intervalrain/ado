package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/rainhu/ado/internal/config"
	"github.com/rainhu/ado/internal/logging"
)

type Client struct {
	cfg    *config.Config
	http   *http.Client
}

func NewClient(cfg *config.Config) *Client {
	return &Client{cfg: cfg, http: &http.Client{}}
}

func (c *Client) do(req *http.Request, result any) error {
	req.SetBasicAuth("", c.cfg.PAT)

	start := time.Now()
	log := logging.L()
	resp, err := c.http.Do(req)
	if err != nil {
		log.Error("http request error",
			"method", req.Method,
			"url", req.URL.String(),
			"elapsed_ms", time.Since(start).Milliseconds(),
			"error", err.Error(),
		)
		return err
	}
	defer resp.Body.Close()

	elapsedMS := time.Since(start).Milliseconds()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		log.Error("http non-2xx",
			"method", req.Method,
			"url", req.URL.String(),
			"status", resp.StatusCode,
			"elapsed_ms", elapsedMS,
		)
		return fmt.Errorf("API %d: %s", resp.StatusCode, string(body))
	}
	log.Info("http ok",
		"method", req.Method,
		"url", req.URL.String(),
		"status", resp.StatusCode,
		"elapsed_ms", elapsedMS,
	)

	if result != nil {
		return json.NewDecoder(resp.Body).Decode(result)
	}
	return nil
}

// DownloadAttachment streams the raw body of a work item attachment URL to w.
func (c *Client) DownloadAttachment(url string, w io.Writer) error {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth("", c.cfg.PAT)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("API %d: %s", resp.StatusCode, string(body))
	}
	_, err = io.Copy(w, resp.Body)
	return err
}

func (c *Client) get(url string, result any) error {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return err
	}
	return c.do(req, result)
}

func (c *Client) delete(url string, result any) error {
	req, err := http.NewRequest("DELETE", url, nil)
	if err != nil {
		return err
	}
	return c.do(req, result)
}

func (c *Client) patch(url string, body any, result any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequest("PATCH", url, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json-patch+json")
	return c.do(req, result)
}

func (c *Client) post(url string, body any, result any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequest("POST", url, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	return c.do(req, result)
}

func (c *Client) put(url string, body any, result any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequest("PUT", url, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	return c.do(req, result)
}

func (c *Client) patchJSON(url string, body any, result any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequest("PATCH", url, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	return c.do(req, result)
}

func (c *Client) BaseURL() string {
	return NormalizeOrg(c.cfg.Org)
}

// NormalizeOrg ensures the org value is a full Azure DevOps URL.
// Accepts both "Advantech-EBO" and "https://dev.azure.com/Advantech-EBO".
func NormalizeOrg(org string) string {
	if strings.HasPrefix(org, "https://") || strings.HasPrefix(org, "http://") {
		return strings.TrimSuffix(org, "/")
	}
	return "https://dev.azure.com/" + strings.TrimSuffix(org, "/")
}

func (c *Client) Project() string {
	return c.cfg.Project
}

func (c *Client) Config() *config.Config {
	return c.cfg
}
