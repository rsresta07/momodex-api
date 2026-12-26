# 🥟 Momodex API

High-performance RESTful backend API built with **Go (Golang)**, **Gin Framework**, and **GORM** for **Momodex** — Nepal's premier One Bite Momo rating platform.

---

## 🌟 Key Features

- **Dual-Scoring System**:
  - **Critic Score (0.0 - 5.0)**: Admin-published overall rating, along with sub-ratings for Achar, Size & Filling, and Value.
  - **Audience Rating (0.0 - 5.0)**: Average of each person's newest rating.
- **Authentication & Role-Based Access Control**:
  - **Google sign-in only**: ID tokens are checked against Google's published keys.
  - **Cookie session**: a signed, HttpOnly cookie that page scripts cannot read.
  - **Role Management**: `admin` (adds spots and logs critic visits) vs `user` (rates and comments).
- **Interactive OpenStreetMap Integration**: Serves coordinates and geocoded data for location search and Leaflet mapping.
- **PostgreSQL**: numbered migrations, applied at startup.
- **Push notifications**: optional, through Firebase. See [docs/NOTIFICATIONS.md](docs/NOTIFICATIONS.md).

---

## 🏗️ Architecture & Project Structure

```
momodex-api/
├── cmd/
│   ├── server/       # Main API entrypoint
│   ├── migrate/      # Database migration runner
│   └── seeder/       # Deletes all spots, reviews and ratings
├── internal/
│   ├── app/          # Gin Router & CORS configuration
│   ├── auth/         # Google sign-in, session cookie and middleware
│   ├── core/         # Models, slugs and score updates
│   ├── notify/       # Push notifications
│   ├── places/       # Place search
│   ├── pkg/db/       # Database connection & migrations
│   └── routes/       # API endpoints & route handlers
├── Makefile          # Build, run, and migration shortcuts
└── .air.toml         # Air live-reloading configuration
```

---

## 🚀 Quick Start & Installation

### Prerequisites
- **Go 1.25+** installed
- **PostgreSQL**, with an empty database for `DATABASE_URL`

### 1. Clone & Setup Environment

```bash
cd momodex-api
cp .env.example .env
```

Fill in `JWT_SECRET`, `GOOGLE_CLIENT_ID` and `ADMIN_EMAIL`; `.env.example` explains each one. The server does not start without `JWT_SECRET`.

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
| `GET` | `/api/v1/auth/config` | Public | Google client ID for the sign-in button |
| `POST` | `/api/v1/auth/google` | Public | Sign in with a Google ID token; sets the session cookie |
| `POST` | `/api/v1/auth/logout` | Public | End the session |
| `GET` | `/api/v1/auth/me` | User / Admin | Get current authenticated user profile |

### 🥟 Momo Spots (`/api/v1/spots`)

| Method | Endpoint | Access | Description |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/spots` | Public | List all spots (Supports `search`, `city`, `specialty`, `sort` filters) |
| `GET` | `/api/v1/spots/:id` | Public | Get single spot details with the critic's visits |
| `POST` | `/api/v1/spots` | **Admin Only** | Create a new Momo spot with official critic scores (0.0 - 5.0) |

### 💬 Reviews & Ratings

| Method | Endpoint | Access | Description |
| :--- | :--- | :--- | :--- |
| `POST` | `/api/v1/spots/:id/reviews` | **Admin Only** | Log a critic visit |
| `GET` | `/api/v1/spots/:id/ratings` | Public | Ratings, newest first |
| `POST` | `/api/v1/spots/:id/ratings` | **Authenticated User** | Rate a spot from 0.0 to 5.0 with a comment, once a day |

Place search, notifications and details: [AGENTS.md](AGENTS.md).

### 🏆 Leaderboard (`/api/v1/leaderboard`)

| Method | Endpoint | Access | Description |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/leaderboard` | Public | Fetch top-rated spots sorted by Official Critic Score |

---

## 📄 License

MIT License © 2026 Momodex
