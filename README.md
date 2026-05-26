# GoClean

A self-contained file cleanup tool that scans your filesystem to find duplicate files, similar images, and large files — all through an intuitive web interface.

## Features

- **Duplicate File Detection** — Finds byte-identical files using XXHash for fast comparison
- **Similar Image Detection** — Identifies visually similar images using perceptual hashing (pHash)
- **Large File Discovery** — Groups files by size tiers (>50MB through >1TB) to help reclaim disk space
- **File Preview** — Built-in preview for images, videos, PDFs, Office documents (docx/xlsx/pptx), EPUB, archives (zip/rar/7z/tar.gz), and text files
- **Incremental Scanning** — Re-scans skip unchanged files using modification time comparison and Bloom filters
- **Single Binary** — Frontend and database are embedded; no external dependencies required at runtime

## Architecture

```
goclean
├── backend/              # Go backend
│   ├── main.go          # Entry point, embeds frontend assets
│   ├── api/             # HTTP API (Fiber v3)
│   ├── cleaner/         # Core logic: scan engine, duplicate/similar/large file detection
│   ├── db3/             # Data persistence (Pebble LSM-Tree KV store)
│   ├── models/          # Data models
│   ├── previewer/       # File preview generation (images, video, PDF, Office, archives, text)
│   ├── utils/           # Hashing, compression, image hashing, encoding utilities
│   ├── config/          # Compile-time constants
│   ├── tracker/         # Performance timing
│   ├── log/             # Structured logging (zerolog)
│   └── Dockerfile       # ARM64 Linux cross-compilation with MuPDF
└── frontend/            # React SPA
    └── src/
        ├── pages/       # Overview, Clean (duplicates/similar/large/files), Delete
        ├── components/  # Reusable UI components (shadcn/ui)
        ├── stores/      # Zustand state management
        └── types/       # TypeScript type definitions
```

### Scan Pipeline

The scanner uses a producer-consumer-collector pipeline for concurrent file processing:

```
filepath.WalkDir (producer)
  → taskChan
    → N × worker goroutines (hash computation, image hash)
      → resultChan
        → collector goroutine (batch writes to Pebble, batch size: 5000)
```

Key optimizations:
- **Adaptive Radix Tree** for in-memory path lookup with `ModTime` comparison to skip unchanged files
- **Bloom Filter** to efficiently detect files that no longer exist on disk
- **Object pooling** (`sync.Pool`) for memory reuse
- **Batch DB writes** to reduce I/O overhead

## Quick Start

### Prerequisites

- Go 1.23+
- Node.js 18+ and Yarn (for frontend development)

### One-Command Binary

Download the prebuilt binary for your platform from Releases, then:

```bash
./goclean -p /path/to/scan
```

Open `http://localhost:8080` in your browser.

### Build from Source

```bash
# Build frontend
cd frontend
yarn install
yarn build

# Build backend (embeds frontend/dist)
cd ../backend
go build -o goclean .

# Run
./goclean -p /path/to/scan -port 8080
```

### Docker (ARM64 Linux)

```bash
cd backend
docker build -t goclean .
docker run -p 8080:8080 -v /path/to/scan:/scan goclean -p /scan
```

## CLI Options

| Flag | Default | Description |
|------|---------|-------------|
| `-p` | (required) | Path to scan for cleaning |
| `-port` | `8080` | Port for the web UI and API |
| `-h` | false | Show help |

## API Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| `POST` | `/api/scan` | Start a file system scan |
| `GET` | `/api/scan-status` | Get current scan progress |
| `GET` | `/api/stats` | Get file statistics summary |
| `GET` | `/api/same-files` | Get duplicate file groups |
| `GET` | `/api/similar-images` | Get similar image groups |
| `GET` | `/api/large-files` | Get large files grouped by size |
| `GET` | `/api/deleted-files` | Get files marked for deletion |
| `POST` | `/api/files-by-type` | Get files filtered by type |
| `GET` | `/api/mini-preview/:fileID` | Get file thumbnail preview |
| `GET` | `/api/full-preview/:fileID` | Get file full preview |
| `POST` | `/api/mark-for-deletion` | Mark files for deletion |
| `POST` | `/api/restore-files` | Restore marked files |
| `POST` | `/api/delete-files` | Permanently delete files from disk |

## Tech Stack

**Backend:** Go 1.23, Fiber v3, Pebble (CockroachDB), Zerolog, XXHash, goimagehash

**Frontend:** React 19, TypeScript, Vite 6, TailwindCSS 4, shadcn/ui (Radix UI), Zustand, Recharts, Framer Motion

## Data Storage

All scan data is stored in `./goc/db/` (relative to the binary). This directory is automatically ignored from scans. No external database setup is needed.

## License

MIT
