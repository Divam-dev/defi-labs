package main

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

type memoryStore struct {
	mu     sync.Mutex
	nextID int
	byID   map[int]FileRecord
	byCID  map[string]int
}

func newMemoryStore() *memoryStore {
	return &memoryStore{
		nextID: 1,
		byID:   make(map[int]FileRecord),
		byCID:  make(map[string]int),
	}
}

func (m *memoryStore) SaveOrGet(filename, cid string) (int, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if existingID, ok := m.byCID[cid]; ok {
		return existingID, true, nil
	}
	id := m.nextID
	m.nextID++
	m.byCID[cid] = id
	m.byID[id] = FileRecord{ID: id, Filename: filename, CID: cid}
	return id, false, nil
}

func (m *memoryStore) GetByID(id int) (*FileRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	rec, ok := m.byID[id]
	if !ok {
		return nil, sql.ErrNoRows
	}
	return &rec, nil
}

type mockIPFS struct {
	mu     sync.Mutex
	files  map[string][]byte
	pinned map[string]bool
	server *httptest.Server
}

func newMockIPFS() *mockIPFS {
	m := &mockIPFS{
		files:  make(map[string][]byte),
		pinned: make(map[string]bool),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v0/add", func(w http.ResponseWriter, r *http.Request) {
		file, header, err := r.FormFile("file")
		if err != nil {
			http.Error(w, "missing file", http.StatusBadRequest)
			return
		}
		defer file.Close()

		data, err := io.ReadAll(file)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		sum := sha256.Sum256(data)
		cid := "Qm" + hex.EncodeToString(sum[:])[:44]

		m.mu.Lock()
		m.files[cid] = data
		m.mu.Unlock()

		_ = json.NewEncoder(w).Encode(IPFSResponse{
			Name: header.Filename,
			Hash: cid,
			Size: "0",
		})
	})

	mux.HandleFunc("/api/v0/cat", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		cid := r.URL.Query().Get("arg")

		m.mu.Lock()
		data, ok := m.files[cid]
		m.mu.Unlock()
		if !ok {
			http.Error(w, "cid not found", http.StatusNotFound)
			return
		}
		_, _ = w.Write(data)
	})

	mux.HandleFunc("/api/v0/pin/add", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		cid := r.URL.Query().Get("arg")

		m.mu.Lock()
		if _, ok := m.files[cid]; !ok {
			m.mu.Unlock()
			http.Error(w, "cid not found", http.StatusNotFound)
			return
		}
		m.pinned[cid] = true
		m.mu.Unlock()

		_ = json.NewEncoder(w).Encode(IPFSPinResponse{Pins: []string{cid}})
	})

	m.server = httptest.NewServer(mux)
	return m
}

func uploadRequest(handler http.Handler, filename string, content []byte) *httptest.ResponseRecorder {
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, _ := writer.CreateFormFile("document", filename)
	_, _ = part.Write(content)
	_ = writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/upload", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestUploadAndDownloadFile(t *testing.T) {
	ipfsMock := newMockIPFS()
	defer ipfsMock.server.Close()

	srv := NewServer(newMemoryStore(), NewIPFSClient(ipfsMock.server.URL), defaultIPFSGateway)
	routes := srv.Routes()

	payload := []byte("Hello Decentralized Storage via IPFS!")
	uploadRec := uploadRequest(routes, "hello.txt", payload)
	if uploadRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on upload, got %d: %s", uploadRec.Code, uploadRec.Body.String())
	}

	var upResp struct {
		ID        int    `json:"id"`
		CID       string `json:"cid"`
		Duplicate bool   `json:"duplicate"`
	}
	if err := json.NewDecoder(uploadRec.Body).Decode(&upResp); err != nil {
		t.Fatal(err)
	}
	if upResp.ID != 1 || upResp.Duplicate || upResp.CID == "" {
		t.Fatalf("unexpected upload response: %+v", upResp)
	}
	t.Logf("[upload] id=%d cid=%s duplicate=%v", upResp.ID, upResp.CID, upResp.Duplicate)

	getReq := httptest.NewRequest(http.MethodGet, "/file?id=1", nil)
	getRec := httptest.NewRecorder()
	routes.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on download, got %d", getRec.Code)
	}
	if !bytes.Equal(getRec.Body.Bytes(), payload) {
		t.Fatalf("downloaded bytes mismatch: got %q", getRec.Body.String())
	}
	if gotCID := getRec.Header().Get("X-IPFS-CID"); gotCID != upResp.CID {
		t.Fatalf("expected X-IPFS-CID=%s, got %s", upResp.CID, gotCID)
	}
	t.Logf("[download] id=1 cid=%s bytes=%d body=%q", upResp.CID, getRec.Body.Len(), getRec.Body.String())
}

func TestDuplicateUploadReturnsExistingID(t *testing.T) {
	ipfsMock := newMockIPFS()
	defer ipfsMock.server.Close()

	srv := NewServer(newMemoryStore(), NewIPFSClient(ipfsMock.server.URL), defaultIPFSGateway)
	routes := srv.Routes()
	content := []byte("identical content produces identical CID")

	first := uploadRequest(routes, "first.txt", content)
	second := uploadRequest(routes, "renamed.txt", content)
	if first.Code != http.StatusOK || second.Code != http.StatusOK {
		t.Fatalf("expected 200 on both uploads, got %d and %d", first.Code, second.Code)
	}

	var r1, r2 struct {
		ID        int    `json:"id"`
		CID       string `json:"cid"`
		Duplicate bool   `json:"duplicate"`
	}
	_ = json.NewDecoder(first.Body).Decode(&r1)
	_ = json.NewDecoder(second.Body).Decode(&r2)

	if r1.CID != r2.CID || r1.ID != r2.ID || r1.Duplicate || !r2.Duplicate {
		t.Fatalf("duplicate deduplication failed: r1=%+v r2=%+v", r1, r2)
	}
	t.Logf("[deduplicate] cid=%s first_id=%d second_id=%d duplicate=%v", r2.CID, r1.ID, r2.ID, r2.Duplicate)
}

func TestPinEndpoint(t *testing.T) {
	ipfsMock := newMockIPFS()
	defer ipfsMock.server.Close()

	srv := NewServer(newMemoryStore(), NewIPFSClient(ipfsMock.server.URL), defaultIPFSGateway)
	routes := srv.Routes()

	upRec := uploadRequest(routes, "pinme.txt", []byte("pin this content"))
	var upResp struct {
		CID string `json:"cid"`
	}
	_ = json.NewDecoder(upRec.Body).Decode(&upResp)

	pinReq := httptest.NewRequest(http.MethodPost, "/pin?cid="+upResp.CID, nil)
	pinRec := httptest.NewRecorder()
	routes.ServeHTTP(pinRec, pinReq)
	if pinRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on pin, got %d: %s", pinRec.Code, pinRec.Body.String())
	}

	var pinResp struct {
		CID    string   `json:"cid"`
		Pins   []string `json:"pins"`
		Status string   `json:"status"`
	}
	_ = json.NewDecoder(pinRec.Body).Decode(&pinResp)
	if pinResp.Status != "pinned" || len(pinResp.Pins) != 1 || pinResp.Pins[0] != upResp.CID {
		t.Fatalf("unexpected pin response: %+v", pinResp)
	}
	t.Logf("[pin] cid=%s status=%s pins=%v", pinResp.CID, pinResp.Status, pinResp.Pins)
}

func TestDownloadNotFoundAndInvalidID(t *testing.T) {
	ipfsMock := newMockIPFS()
	defer ipfsMock.server.Close()

	srv := NewServer(newMemoryStore(), NewIPFSClient(ipfsMock.server.URL), defaultIPFSGateway)
	routes := srv.Routes()

	badRec := httptest.NewRecorder()
	routes.ServeHTTP(badRec, httptest.NewRequest(http.MethodGet, "/file?id=abc", nil))
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid id, got %d", badRec.Code)
	}

	missingRec := httptest.NewRecorder()
	routes.ServeHTTP(missingRec, httptest.NewRequest(http.MethodGet, "/file?id=999", nil))
	if missingRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing id, got %d", missingRec.Code)
	}
	t.Logf("[errors] invalid_id=%d missing_id=%d", badRec.Code, missingRec.Code)
}
