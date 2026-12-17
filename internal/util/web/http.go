package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"reflect"
	"time"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
)

var httpClient = &http.Client{Timeout: time.Second * 30}

// httpRequest sends an HTTP request and returns a generic response body.
//
// It does not log failures: the returned error names the method and the host (never the full URL, which may carry a
// webhook secret or a query string) and the caller logs it once.
func httpRequest[R any, T any](method, url string, headers map[string]string, data T) (res R, err error) {
	host := hostOf(url)
	var body io.Reader
	// Check whether data is the zero value of its type
	if !reflect.ValueOf(data).IsZero() {
		jsonData, err := json.Marshal(data)
		if err != nil {
			return res, fmt.Errorf("%s %s: encode request body: %w", method, host, err)
		}
		body = bytes.NewBuffer(jsonData)
	}

	req, err := http.NewRequest(method, url, body)
	if err != nil {
		// *url.Error quotes the full URL; keep only the reason
		var uerr *neturl.Error
		if errors.As(err, &uerr) {
			err = uerr.Err
		}
		return res, fmt.Errorf("%s %s: invalid request URL: %w", method, host, err)
	}

	// Set the custom HTTP headers
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		// *url.Error embeds the full request URL (it may carry a webhook secret or query string); keep only the cause.
		var uerr *neturl.Error
		if errors.As(err, &uerr) {
			err = uerr.Err
		}
		return res, fmt.Errorf("%s %s: %w", method, host, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		// Read the response body
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			panic(err)
		}
		return res, fmt.Errorf("%s %s: server returned non-OK status: %v, body %d bytes", method, host, resp.Status, len(body))
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return res, fmt.Errorf("%s %s: read response body: %w", method, host, err)
	}

	if len(respBody) != 0 {
		// Check whether the response content is valid JSON
		if json.Valid(respBody) {
			err = json.Unmarshal(respBody, &res)
			if err != nil {
				return res, fmt.Errorf("%s %s: decode response body (%d bytes): %w", method, host, len(respBody), err)
			}
		} else {
			// e.g. a Slack webhook answers the plain text "ok": the zero value is returned as success
			log.Debugf("%s %s: response body is not JSON (%d bytes), returning the zero value", method, host, len(respBody))
		}
	}

	return res, nil
}

// hostOf returns the host of rawURL for error messages, or "<invalid URL>".
func hostOf(rawURL string) string {
	u, err := neturl.Parse(rawURL)
	if err != nil || u.Host == "" {
		return "<invalid URL>"
	}
	return u.Host
}

// GetAPI sends an HTTP GET request to the given URL and returns a generic response body
func GetAPI[R any](url string, headers map[string]string) (res R, err error) {
	var noBody struct{}
	return httpRequest[R, struct{}]("GET", url, headers, noBody)
}

// PostAPI sends an HTTP POST request to the given URL and returns a generic response body
func PostAPI[R any, T any](url string, headers map[string]string, data T) (res R, err error) {
	return httpRequest[R, T]("POST", url, headers, data)
}

// DeleteAPI sends an HTTP DELETE request to the given URL and returns a generic response body
func DeleteAPI[R any](url string, headers map[string]string) (res R, err error) {
	var noBody struct{}
	return httpRequest[R, struct{}]("DELETE", url, headers, noBody)
}

// PutAPI sends an HTTP PUT request to the given URL and returns a generic response body
func PutAPI[R any, T any](url string, headers map[string]string, data T) (res R, err error) {
	return httpRequest[R, T]("PUT", url, headers, data)
}
