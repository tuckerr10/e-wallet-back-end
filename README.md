# Wallet Frenzy (E-Wallet) Backend

Backend API for the **Wallet Frenzy** E-Wallet application. Built using Golang, Gin Framework, and GORM. It handles user authentication (via Firebase), wallet balance, transactions, OTP (Email & Firebase), and integration with external merchants (such as Bag Store).

## Technologies Used
- **Language**: [Golang](https://go.dev/) (Go 1.21)
- **Framework**: [Gin](https://gin-gonic.com/)
- **Database**: MySQL (via [GORM](https://gorm.io/))
- **Cache & Session**: [Redis](https://redis.io/)
- **Authentication**: [Firebase Admin SDK](https://firebase.google.com/docs/admin/setup) & Custom JWT
- **Email Service**: Gomail

## Folder Structure
```
.
├── config/             # Configuration loader (.env parser)
├── database/           # Database initialization (MySQL, Redis, Firebase)
├── handlers/           # HTTP controllers for endpoints (Auth, OTP, Payment)
├── middleware/         # Gin middlewares (JWT Auth, Logger, CORS)
├── models/             # GORM models (User, Account, Transaction, OTP)
├── postman/            # Postman collection for API testing
├── routes/             # API Router definitions
├── services/           # Core business logic (JWT, OTP, Email, Firebase)
├── .env.example        # Example environment variables
├── main.go             # Application entry point
├── go.mod / go.sum     # Go module dependencies
└── dump_users.go       # Utility script for user management
```

## Key Features & Endpoints

### 1. Authentication (`/v1/auth`)
- `POST /verify-token`: Verify Firebase token and issue JWT.
- `POST /register`: Register a new user with OTP verification.
- `GET /me`: Get current user profile.
- `POST /connection/toggle`: Connect/Disconnect third-party merchant accounts (e.g., Bag Store).
- `GET /connection/status-by-uid/:uid`: Check merchant connection status using UID (public).

### 2. OTP & 2FA (`/v1/otp`)
- `POST /send-firebase`: Send OTP via Firebase.
- `POST /send-email`: Send OTP via Email (SMTP).
- `POST /confirm`: Confirm sent OTP.
- `POST /totp/register` & `/verify`: Register and verify Time-based OTP (Google Authenticator).

### 3. Account & Balance (`/v1/account`)
- `GET /`: Retrieve wallet balance.
- `GET /transactions`: Retrieve transaction history.

### 4. Payments (`/v1/payment`)
- `POST /topup`: Top up wallet balance.
- `POST /transfer`: Transfer balance to another user.
- `GET /bagstore/cart` & `POST /bagstore/checkout`: Fetch and checkout Bag Store cart using wallet balance.
- `POST /merchant-pay`: Direct merchant deduction endpoint (called by Merchants via deeplink/backend integration).

## Getting Started

### Prerequisites
- Go 1.21 or higher
- MySQL database running
- Redis server running
- Firebase project setup with Admin SDK JSON key

### Installation
1. Clone the repository.
2. Run `go mod tidy` to install dependencies.
3. Create a `.env` file based on `.env.example` (or configure your own).
   ```env
   PORT=8081
   DB_DSN=user:password@tcp(127.0.0.1:3306)/emoney?charset=utf8mb4&parseTime=True&loc=Local
   REDIS_ADDR=127.0.0.1:6379
   JWT_SECRET=your_secret_key
   SMTP_HOST=smtp.example.com
   SMTP_PORT=587
   SMTP_USER=your_email@example.com
   SMTP_PASS=your_email_password
   FIREBASE_KEY_PATH=./path-to-firebase-adminsdk.json
   ```
4. Run the server:
   ```bash
   go run main.go
   ```
   The server will start on `http://localhost:8081` (or whatever `PORT` you defined).

## Postman Collection
You can find the Postman collection inside the `postman/` directory. Import `emoney-2fa.postman_collection.json` into Postman to test the APIs quickly.
