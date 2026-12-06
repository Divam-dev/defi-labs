package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// IPFSResponse represents the JSON response from Kubo /api/v0/add.
type IPFSResponse struct {
	Name string `json:"Name"`
	Hash string `json:"Hash"`
	Size string `json:"Size"`
}

// IPFSPinResponse represents the JSON response from Kubo /api/v0/pin/add.
type IPFSPinResponse struct {
	Pins []string `json:"Pins"`
}

// IPFSClient communicates with an IPFS Kubo node via its HTTP RPC API.
type IPFSClient struct {
	baseURL    string
	httpClient *http.Client
}

// NewIPFSClient creates an IPFS RPC client targeting the given base URL.
func NewIPFSClient(baseURL string) *IPFSClient {
	return &IPFSClient{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

// Add uploads file bytes to IPFS and returns the resulting content identifier (CID).
func (c *IPFSClient) Add(fileContent []byte, filename string) (string, error) {
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(fileContent); err != nil {
		return "", err
	}
	if err := writer.Close(); err != nil {
		return "", err
	}

	req, err := http.NewRequest(http.MethodPost, c.baseURL+"/api/v0/add", body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", fmt.Errorf("ipfs add failed with status %d: %s", resp.StatusCode, strings.TrimSpace(string(errBody)))
	}

	var ipfsRes IPFSResponse
	if err := json.NewDecoder(resp.Body).Decode(&ipfsRes); err != nil {
		return "", err
	}
	if ipfsRes.Hash == "" {
		return "", fmt.Errorf("ipfs add returned an empty CID")
	}
	return ipfsRes.Hash, nil
}

// Cat retrieves raw file bytes for a CID using POST /api/v0/cat.
func (c *IPFSClient) Cat(cid string) ([]byte, error) {
	endpoint := fmt.Sprintf("%s/api/v0/cat?arg=%s", c.baseURL, url.QueryEscape(cid))
	req, err := http.NewRequest(http.MethodPost, endpoint, nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("ipfs cat failed with status %d: %s", resp.StatusCode, strings.TrimSpace(string(errBody)))
	}

	return io.ReadAll(resp.Body)
}

// PinAdd pins a CID on the local IPFS node so garbage collection preserves it.
func (c *IPFSClient) PinAdd(cid string) ([]string, error) {
	endpoint := fmt.Sprintf("%s/api/v0/pin/add?arg=%s", c.baseURL, url.QueryEscape(cid))
	req, err := http.NewRequest(http.MethodPost, endpoint, nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("ipfs pin failed with status %d: %s", resp.StatusCode, strings.TrimSpace(string(errBody)))
	}

	var pinRes IPFSPinResponse
	if err := json.NewDecoder(resp.Body).Decode(&pinRes); err != nil {
		return nil, err
	}
	return pinRes.Pins, nil
}
