package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	defaultDBDSN       = "host=127.0.0.1 port=5433 user=devuser password=devpassword dbname=ipfs_lab sslmode=disable"
	defaultIPFSAPI     = "http://127.0.0.1:5001"
	defaultIPFSGateway = "http://127.0.0.1:8081"
	defaultServerAddr  = ":8080"
)

// Server handles HTTP requests backed by PostgreSQL and IPFS.
type Server struct {
	store      FileStore
	ipfs       *IPFSClient
	gatewayURL string
}

// NewServer constructs an HTTP server instance.
func NewServer(store FileStore, ipfs *IPFSClient, gatewayURL string) *Server {
	return &Server{
		store:      store,
		ipfs:       ipfs,
		gatewayURL: strings.TrimRight(gatewayURL, "/"),
	}
}

// Routes registers all REST endpoints.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/upload", s.handleFileUpload)
	mux.HandleFunc("/file", s.handleFileDownload)
	mux.HandleFunc("/pin", s.handlePin)
	return mux
}

func (s *Server) handleFileUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if err := r.ParseMultipartForm(10 << 20); err != nil {
		http.Error(w, "failed to parse multipart form", http.StatusBadRequest)
		return
	}

	file, header, err := r.FormFile("document")
	if err != nil {
		http.Error(w, "missing document form field", http.StatusBadRequest)
		return
	}
	defer file.Close()

	fileBytes, err := io.ReadAll(file)
	if err != nil {
		http.Error(w, "failed to read file bytes", http.StatusInternalServerError)
		return
	}

	cid, err := s.ipfs.Add(fileBytes, header.Filename)
	if err != nil {
		http.Error(w, fmt.Sprintf("ipfs upload error: %v", err), http.StatusBadGateway)
		return
	}

	id, duplicate, err := s.store.SaveOrGet(header.Filename, cid)
	if err != nil {
		http.Error(w, "failed to store file metadata", http.StatusInternalServerError)
		return
	}

	msg := "Uploaded to IPFS successfully"
	if duplicate {
		msg = "CID already exists; returning existing record ID"
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"id":          id,
		"cid":         cid,
		"duplicate":   duplicate,
		"gateway_url": fmt.Sprintf("%s/ipfs/%s", s.gatewayURL, cid),
		"message":     msg,
	})
}

func (s *Server) handleFileDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	idParam := r.URL.Query().Get("id")
	id, err := strconv.Atoi(idParam)
	if err != nil || id <= 0 {
		http.Error(w, "invalid file id", http.StatusBadRequest)
		return
	}

	rec, err := s.store.GetByID(id)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "file record not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "database lookup error", http.StatusInternalServerError)
		return
	}

	data, err := s.ipfs.Cat(rec.CID)
	if err != nil {
		http.Error(w, fmt.Sprintf("ipfs cat error: %v", err), http.StatusBadGateway)
		return
	}

	safeName := strings.ReplaceAll(filepath.Base(rec.Filename), `"`, "")
	w.Header().Set("Content-Type", http.DetectContentType(data))
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, safeName))
	w.Header().Set("X-IPFS-CID", rec.CID)
	_, _ = w.Write(data)
}

func (s *Server) handlePin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	cid := strings.TrimSpace(r.URL.Query().Get("cid"))
	if cid == "" {
		http.Error(w, "missing cid query parameter", http.StatusBadRequest)
		return
	}

	pins, err := s.ipfs.PinAdd(cid)
	if err != nil {
		http.Error(w, fmt.Sprintf("ipfs pin error: %v", err), http.StatusBadGateway)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"cid":    cid,
		"pins":   pins,
		"status": "pinned",
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func main() {
	dsn := envOrDefault("DB_DSN", defaultDBDSN)
	ipfsAPI := envOrDefault("IPFS_API_URL", defaultIPFSAPI)
	ipfsGateway := envOrDefault("IPFS_GATEWAY_URL", defaultIPFSGateway)
	addr := envOrDefault("SERVER_ADDR", defaultServerAddr)

	store, err := InitDB(dsn)
	if err != nil {
		log.Fatalf("database initialization error: %v", err)
	}
	defer store.Close()

	srv := NewServer(store, NewIPFSClient(ipfsAPI), ipfsGateway)
	log.Printf("IPFS backend listening on %s (IPFS RPC: %s)", addr, ipfsAPI)
	log.Fatal(http.ListenAndServe(addr, srv.Routes()))
}
