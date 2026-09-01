# 🥟 Momodex API

High-performance RESTful backend API built with **Go (Golang)**, **Gin Framework**, and **GORM** for **Momodex** — Nepal's premier One Bite Momo rating platform.

---

## 🌟 Key Features

- **Dual-Scoring System**:
  - **Critic Score (0.0 - 5.0)**: Admin-published overall rating, along with sub-ratings for Achar, Size & Filling, and Value.
  - **Audience Rating (0.0 - 5.0)**: Aggregated rating computed automatically from user comments and marks.
- **Authentication & Role-Based Access Control**:
  - **JWT Middleware**: Secure token-based authorization.
  - **Google OAuth Integration**: Verify Google ID Tokens (`/api/v1/auth/google`).
  - **Role Management**: `admin` (can create/update Momo spots and official reviews) vs `user` (can post comments and rating marks).
- **Interactive OpenStreetMap Integration**: Serves coordinates and geocoded data for location search and Leaflet mapping.
- **PostgreSQL / SQLite Database**: GORM ORM support with automatic migrations.

---

## 🏗️ Architecture & Project Structure

```
momodex-api/
├── cmd/
│   ├── server/       # Main API entrypoint
│   ├── migrate/      # Database migration runner
│   └── seeder/       # Database reset & seed script
├── internal/
│   ├── app/          # Gin Router & CORS configuration
│   ├── auth/         # JWT generation, Middleware, and Google OAuth handlers
│   ├── core/         # Domain models (MomoSpot, Comment, User) & slug utilities
│   ├── pkg/db/       # Database connection & GORM setup
│   └── routes/       # API endpoints & route handlers
├── Makefile          # Build, run, and migration shortcuts
└── .air.toml         # Air live-reloading configuration
```

---

## 🚀 Quick Start & Installation

### Prerequisites
- **Go 1.22+** installed
- **PostgreSQL** (optional, defaults to SQLite for local development)

### 1. Clone & Setup Environment

```bash
cd momodex-api
cp .env.example .env
```

Environment Variables (`.env`):
```env
PORT=8080
DB_HOST=localhost
DB_PORT=5432
DB_USER=postgres
DB_PASSWORD=postgres
DB_NAME=momodex
JWT_SECRET=your-super-secret-jwt-key
ADMIN_EMAIL=admin@momodex.np
```

### 2. Run Database Migrations & Start Server

Using **Makefile**:
```bash
make dev
```

Or using standard Go commands:
```bash
go run ./cmd/server/main.go
```

The API will start listening on `http://localhost:8080`.

---

## 📡 API Endpoints

### 🔐 Authentication (`/api/v1/auth`)

| Method | Endpoint | Access | Description |
| :--- | :--- | :--- | :--- |
| `POST` | `/api/v1/auth/google` | Public | Authenticate with Google OAuth credential |
| `POST` | `/api/v1/auth/demo-login` | Public | Quick instant sign-in (`admin` or `user` role) |
| `GET` | `/api/v1/auth/me` | User / Admin | Get current authenticated user profile |

### 🥟 Momo Spots (`/api/v1/spots`)

| Method | Endpoint | Access | Description |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/spots` | Public | List all spots (Supports `search`, `city`, `specialty`, `sort` filters) |
| `GET` | `/api/v1/spots/:id` | Public | Get single spot details with review history & audience comments |
| `POST` | `/api/v1/spots` | **Admin Only** | Create a new Momo spot with official critic scores (0.0 - 5.0) |

### 💬 Audience Comments & Ratings (`/api/v1/comments`)

| Method | Endpoint | Access | Description |
| :--- | :--- | :--- | :--- |
| `POST` | `/api/v1/comments` | **Authenticated User** | Post a comment & rate a spot from 0.0 to 5.0 marks |

### 🏆 Leaderboard (`/api/v1/leaderboard`)

| Method | Endpoint | Access | Description |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/leaderboard` | Public | Fetch top-rated spots sorted by Official Critic Score |

---

## 📄 License

MIT License © 2026 Momodex
