// Package vault reads and writes Vault or OpenBao KV version 2 secrets over the HTTP API.
package vault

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
)

// ErrNotFound means the path holds no live version.
var ErrNotFound = errors.New("not found")

// ErrPermissionDenied means the token's policy does not allow the request.
var ErrPermissionDenied = errors.New("permission denied")

// NotLiveError is ErrNotFound for a read, with the version check-and-set must name to write the path:
// 0 when the path has no version, the current version when that version is deleted or destroyed.
type NotLiveError struct {
	Version int
}

func (e *NotLiveError) Error() string { return ErrNotFound.Error() }

// Is makes errors.Is(err, ErrNotFound) hold.
func (e *NotLiveError) Is(target error) bool { return target == ErrNotFound }

// Metadata is what the metadata endpoint says about a path, readable without access to its data.
type Metadata struct {
	CurrentVersion int
	Live           bool
	Custom         map[string]string
}

// Client talks to one Vault or OpenBao server.
type Client struct {
	Addr      string
	Token     string
	Namespace string
	HTTP      *http.Client
}

// Secret is the current version of a KV v2 path, with the path's custom metadata. Data holds every field as
// text; Typed holds the fields that are not strings once more, as the vault stores them.
type Secret struct {
	Data    map[string]string
	Typed   map[string]json.RawMessage
	Version int
	Custom  map[string]string
}

// Fields returns the field names at the path.
func (s *Secret) Fields() map[string]bool {
	out := map[string]bool{}
	for k := range s.Data {
		out[k] = true
	}
	return out
}

func (c *Client) do(ctx context.Context, method, path string, body any, out any) error {
	return c.send(ctx, method, path, "application/json", body, out)
}

func (c *Client) send(ctx context.Context, method, path, contentType string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(b)
	}
	u := strings.TrimRight(c.Addr, "/") + "/v1/" + path
	req, err := http.NewRequestWithContext(ctx, method, u, reader)
	if err != nil {
		return err
	}
	req.Header.Set("X-Vault-Token", c.Token)
	req.Header.Set("X-Vault-Request", "true")
	if c.Namespace != "" {
		req.Header.Set("X-Vault-Namespace", c.Namespace)
	}
	if body != nil {
		req.Header.Set("Content-Type", contentType)
	}
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, unwrapURL(err))
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	switch {
	case resp.StatusCode == http.StatusNotFound:
		if out != nil && len(raw) > 0 {
			_ = json.Unmarshal(raw, out)
		}
		return ErrNotFound
	case resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("%s %s: %w; the token's policy does not allow it", method, path, ErrPermissionDenied)
	case resp.StatusCode >= 300:
		return fmt.Errorf("%s %s: HTTP %d: %s", method, path, resp.StatusCode, apiErrors(raw))
	}
	if out != nil && len(raw) > 0 {
		return json.Unmarshal(raw, out)
	}
	return nil
}

func unwrapURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

func apiErrors(raw []byte) string {
	var e struct {
		Errors []string `json:"errors"`
	}
	if json.Unmarshal(raw, &e) == nil && len(e.Errors) > 0 {
		return strings.Join(e.Errors, "; ")
	}
	return "no error message"
}

func escape(path string) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

// Read returns the current version at mount/path. When the path has no version, or its current version
// is deleted or destroyed, the error is a *NotLiveError, which matches ErrNotFound.
func (c *Client) Read(ctx context.Context, mount, path string) (*Secret, error) {
	var resp struct {
		Data struct {
			Data     map[string]json.RawMessage `json:"data"`
			Metadata struct {
				Version   int               `json:"version"`
				Destroyed bool              `json:"destroyed"`
				Deletion  string            `json:"deletion_time"`
				Custom    map[string]string `json:"custom_metadata"`
			} `json:"metadata"`
		} `json:"data"`
	}
	err := c.do(ctx, http.MethodGet, escape(mount)+"/data/"+escape(path), nil, &resp)
	md := resp.Data.Metadata
	if errors.Is(err, ErrNotFound) {
		return nil, &NotLiveError{Version: md.Version}
	}
	if err != nil {
		return nil, err
	}
	if resp.Data.Data == nil || md.Destroyed || deleted(md.Deletion, time.Now()) {
		return nil, &NotLiveError{Version: md.Version}
	}
	s := &Secret{Data: map[string]string{}, Typed: map[string]json.RawMessage{}, Version: md.Version, Custom: md.Custom}
	for k, raw := range resp.Data.Data {
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		switch t := v.(type) {
		case string:
			s.Data[k] = t
		default:
			b, _ := json.Marshal(t)
			s.Data[k] = string(b)
			s.Typed[k] = raw
		}
	}
	return s, nil
}

func deleted(deletionTime string, now time.Time) bool {
	if deletionTime == "" {
		return false
	}
	t, err := time.Parse(time.RFC3339Nano, deletionTime)
	return err == nil && !t.After(now)
}

// Write stores data as the whole next version, check-and-set against version: 0 when the path has no
// version, otherwise its current version, so a concurrent write is refused rather than lost. Over an
// existing version it needs update on the data path, on a new path create.
func (c *Client) Write(ctx context.Context, mount, path string, data map[string]any, version int) (int, error) {
	body := map[string]any{"data": data, "options": map[string]any{"cas": version}}
	var resp struct {
		Data struct {
			Version int `json:"version"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodPost, escape(mount)+"/data/"+escape(path), body, &resp); err != nil {
		return 0, err
	}
	return resp.Data.Version, nil
}

// Patch merges data into the live current version as the next version, check-and-set against version,
// keeping every field it does not name. It needs only patch on the data path, not read, and fails with
// ErrNotFound when the current version is deleted or destroyed.
func (c *Client) Patch(ctx context.Context, mount, path string, data map[string]string, version int) (int, error) {
	body := map[string]any{"data": data, "options": map[string]any{"cas": version}}
	var resp struct {
		Data struct {
			Version int `json:"version"`
		} `json:"data"`
	}
	if err := c.send(ctx, http.MethodPatch, escape(mount)+"/data/"+escape(path), "application/merge-patch+json", body, &resp); err != nil {
		return 0, err
	}
	return resp.Data.Version, nil
}

// Metadata reads the path's metadata: its current version, whether that version is live, and its custom
// metadata. It returns ErrNotFound when the path has no metadata at all.
func (c *Client) Metadata(ctx context.Context, mount, path string) (*Metadata, error) {
	var resp struct {
		Data struct {
			CurrentVersion int               `json:"current_version"`
			Custom         map[string]string `json:"custom_metadata"`
			Versions       map[string]struct {
				Deletion  string `json:"deletion_time"`
				Destroyed bool   `json:"destroyed"`
			} `json:"versions"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodGet, escape(mount)+"/metadata/"+escape(path), nil, &resp); err != nil {
		return nil, err
	}
	m := &Metadata{CurrentVersion: resp.Data.CurrentVersion, Custom: map[string]string{}}
	for k, v := range resp.Data.Custom {
		m.Custom[k] = v
	}
	if v, ok := resp.Data.Versions[fmt.Sprint(m.CurrentVersion)]; ok && m.CurrentVersion > 0 {
		m.Live = !v.Destroyed && !deleted(v.Deletion, time.Now())
	}
	return m, nil
}

// MergeMetadata merges custom metadata into the path's metadata, keeping keys it does not name
// and removing keys it gives an empty value.
func (c *Client) MergeMetadata(ctx context.Context, mount, path string, custom map[string]string) error {
	var resp struct {
		Data struct {
			Custom map[string]string `json:"custom_metadata"`
		} `json:"data"`
	}
	merged := map[string]string{}
	err := c.do(ctx, http.MethodGet, escape(mount)+"/metadata/"+escape(path), nil, &resp)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	for k, v := range resp.Data.Custom {
		merged[k] = v
	}
	for k, v := range custom {
		if v == "" {
			delete(merged, k)
			continue
		}
		merged[k] = v
	}
	return c.do(ctx, http.MethodPost, escape(mount)+"/metadata/"+escape(path), map[string]any{"custom_metadata": merged}, nil)
}

// Self returns the display name of the token, for the seeded-by record.
func (c *Client) Self(ctx context.Context) (string, error) {
	var resp struct {
		Data struct {
			DisplayName string `json:"display_name"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodGet, "auth/token/lookup-self", nil, &resp); err != nil {
		return "", err
	}
	return resp.Data.DisplayName, nil
}
