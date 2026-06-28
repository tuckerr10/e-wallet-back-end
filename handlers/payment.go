package handlers

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"emoney-2fa/models"
	"emoney-2fa/services"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type PaymentHandler struct {
	db     *gorm.DB
	otpSvc *services.OTPService
}

func NewPaymentHandler(db *gorm.DB, otpSvc *services.OTPService) *PaymentHandler {
	return &PaymentHandler{db: db, otpSvc: otpSvc}
}

type TransferRequest struct {
	Amount      float64 `json:"amount" binding:"required,gt=0"`
	Description string  `json:"description"`
	OTPCode     string  `json:"otp_code" binding:"required"`
	OTPType     string  `json:"otp_type" binding:"required"` // "firebase" | "email" | "totp"
}

type TopUpRequest struct {
	Amount float64 `json:"amount" binding:"required,gt=0"`
}

// GET /v1/account
func (h *PaymentHandler) GetAccount(c *gin.Context) {
	userID := c.GetUint("user_id")

	var account models.Account
	if err := h.db.Where("user_id = ?", userID).First(&account).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"success": false,
			"message": "Akun tidak ditemukan",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"id":         account.ID,
			"user_id":    account.UserID,
			"balance":    account.Balance,
			"created_at": account.CreatedAt.In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02T15:04:05+07:00"),
		},
	})
}

// GET /v1/account/transactions
func (h *PaymentHandler) GetTransactions(c *gin.Context) {
	userID := c.GetUint("user_id")

	var account models.Account
	if err := h.db.Where("user_id = ?", userID).First(&account).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"success": false,
			"message": "Akun tidak ditemukan",
		})
		return
	}

	var transactions []models.Transaction
	h.db.Where("account_id = ?", account.ID).Order("created_at desc").Limit(20).Find(&transactions)

	var result []map[string]interface{}
	for _, t := range transactions {
		result = append(result, map[string]interface{}{
			"id":             t.ID,
			"account_id":     t.AccountID,
			"amount":         t.Amount,
			"type":           t.Type,
			"description":    t.Description,
			"balance_before": t.BalanceBefore,
			"balance_after":  t.BalanceAfter,
			"created_at":     t.CreatedAt.In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02T15:04:05+07:00"),
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    result,
	})
}

// POST /v1/payment/topup (tanpa OTP - untuk testing)
func (h *PaymentHandler) TopUp(c *gin.Context) {
	userID := c.GetUint("user_id")

	var req TopUpRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "amount diperlukan dan harus lebih dari 0",
		})
		return
	}

	var account models.Account
	if err := h.db.Where("user_id = ?", userID).First(&account).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"success": false,
			"message": "Akun tidak ditemukan",
		})
		return
	}

	err := h.db.Transaction(func(tx *gorm.DB) error {
		balanceBefore := account.Balance
		account.Balance += req.Amount

		if err := tx.Save(&account).Error; err != nil {
			return err
		}

		trx := models.Transaction{
			AccountID:     account.ID,
			Amount:        req.Amount,
			Type:          "credit",
			Description:   "Top Up Saldo",
			BalanceBefore: balanceBefore,
			BalanceAfter:  account.Balance,
		}
		return tx.Create(&trx).Error
	})

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": "Gagal melakukan top up",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Top up berhasil",
		"data": gin.H{
			"balance": account.Balance,
			"amount":  req.Amount,
		},
	})
}

// POST /v1/payment/transfer
func (h *PaymentHandler) Transfer(c *gin.Context) {
	userID := c.GetUint("user_id")

	var req TransferRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "Semua field diperlukan: amount, otp_code, otp_type",
		})
		return
	}

	// Verify OTP
	otpValid := false
	ctx := c.Request.Context()

	switch req.OTPType {
	case "dummy":
		otpValid = true
	case models.OTPTypeFirebase, models.OTPTypeEmail:
		otpValid = h.otpSvc.VerifyOTPRedis(ctx, userID, req.OTPCode, req.OTPType)
	case "totp":
		var user models.User
		if err := h.db.First(&user, userID).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{
				"success": false,
				"message": "User tidak ditemukan",
			})
			return
		}
		valid, err := h.otpSvc.VerifyTOTP(ctx, &user, req.OTPCode)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"success": false,
				"message": err.Error(),
			})
			return
		}
		otpValid = valid
	default:
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "otp_type harus 'firebase', 'email', atau 'totp'",
		})
		return
	}

	if !otpValid {
		c.JSON(http.StatusUnauthorized, gin.H{
			"success":    false,
			"message":    "OTP tidak valid atau sudah kadaluarsa",
			"error_code": "INVALID_OTP",
		})
		return
	}

	var account models.Account
	if err := h.db.Where("user_id = ?", userID).First(&account).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"success": false,
			"message": "Akun tidak ditemukan",
		})
		return
	}

	if account.Balance < req.Amount {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":    false,
			"message":    "Saldo tidak cukup",
			"error_code": "INSUFFICIENT_BALANCE",
			"data": gin.H{
				"balance": account.Balance,
				"amount":  req.Amount,
			},
		})
		return
	}

	var trx models.Transaction
	err := h.db.Transaction(func(tx *gorm.DB) error {
		balanceBefore := account.Balance
		account.Balance -= req.Amount

		if err := tx.Save(&account).Error; err != nil {
			return err
		}

		desc := req.Description
		if desc == "" {
			desc = "Transfer / Pembayaran"
		}

		trx = models.Transaction{
			AccountID:     account.ID,
			Amount:        req.Amount,
			Type:          "debit",
			Description:   desc,
			BalanceBefore: balanceBefore,
			BalanceAfter:  account.Balance,
		}
		return tx.Create(&trx).Error
	})

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": "Gagal melakukan transfer",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Transfer berhasil",
		"data": gin.H{
			"transaction_id": trx.ID,
			"amount":         req.Amount,
			"description":    trx.Description,
			"balance_before": trx.BalanceBefore,
			"balance_after":  trx.BalanceAfter,
			"created_at":     trx.CreatedAt.In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02T15:04:05+07:00"),
		},
	})
}

// POST /v1/payment/merchant-pay
// Endpoint ini dipanggil oleh merchant (BagStore) untuk memotong saldo user
// menggunakan Firebase UID / email — tanpa OTP karena merchant yang request.
type MerchantPayRequest struct {
	MerchantUserToken string  `json:"merchant_user_token" binding:"required"`
	Amount            float64 `json:"amount" binding:"required,gt=0"`
	Description       string  `json:"description"`
	Reference         string  `json:"reference"`
	MerchantID        string  `json:"merchant_id"`
}

func (h *PaymentHandler) MerchantPay(c *gin.Context) {
	var req MerchantPayRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "merchant_user_token dan amount diperlukan",
		})
		return
	}

	// Cari user berdasarkan firebase_uid atau email
	var user models.User
	var dbErr error
	if strings.Contains(req.MerchantUserToken, "@") {
		dbErr = h.db.Where("email = ?", req.MerchantUserToken).First(&user).Error
	} else {
		dbErr = h.db.Where("firebase_uid = ?", req.MerchantUserToken).First(&user).Error
	}

	if dbErr != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"success": false,
			"message": "User tidak ditemukan di Wallet Frenzy",
		})
		return
	}

	// Cari akun user
	var account models.Account
	if err := h.db.Where("user_id = ?", user.ID).First(&account).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"success": false,
			"message": "Akun wallet tidak ditemukan",
		})
		return
	}

	// Cek saldo cukup
	if account.Balance < req.Amount {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":    false,
			"message":    "Saldo tidak cukup",
			"error_code": "INSUFFICIENT_BALANCE",
			"data": gin.H{
				"balance": account.Balance,
				"amount":  req.Amount,
			},
		})
		return
	}

	// Potong saldo dalam transaksi
	var trx models.Transaction
	err := h.db.Transaction(func(tx *gorm.DB) error {
		balanceBefore := account.Balance
		account.Balance -= req.Amount

		if err := tx.Save(&account).Error; err != nil {
			return err
		}

		desc := req.Description
		if desc == "" {
			desc = "Pembayaran Merchant"
		}
		if req.MerchantID != "" {
			desc = desc + " [" + req.MerchantID + "]"
		}

		trx = models.Transaction{
			AccountID:     account.ID,
			Amount:        req.Amount,
			Type:          "debit",
			Description:   desc,
			BalanceBefore: balanceBefore,
			BalanceAfter:  account.Balance,
		}
		return tx.Create(&trx).Error
	})

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": "Gagal memproses pembayaran",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Pembayaran berhasil",
		"data": gin.H{
			"transaction_id": trx.ID,
			"amount":         req.Amount,
			"description":    trx.Description,
			"balance_before": trx.BalanceBefore,
			"balance_after":  trx.BalanceAfter,
			"reference":      req.Reference,
			"created_at":     trx.CreatedAt.In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02T15:04:05+07:00"),
		},
	})
}

// GET /v1/payment/bagstore/cart
func (h *PaymentHandler) GetBagStoreCart(c *gin.Context) {
	userID := c.GetUint("user_id")

	var user models.User
	if err := h.db.First(&user, userID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "User tidak ditemukan"})
		return
	}

	firebaseUID := user.Email
	if firebaseUID == "" {
		firebaseUID = user.FirebaseUID // Fallback if no email
	}

	// Call Bag Store Backend internal API
	url := "http://localhost:8080/v1/internal/cart?user_id=" + firebaseUID
	resp, err := http.Get(url)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "Gagal terhubung ke Bag Store", "error": err.Error()})
		return
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var result map[string]interface{}
	json.Unmarshal(body, &result)

	c.JSON(resp.StatusCode, result)
}

// POST /v1/payment/bagstore/checkout
func (h *PaymentHandler) CheckoutBagStoreCart(c *gin.Context) {
	userID := c.GetUint("user_id")

	var user models.User
	if err := h.db.First(&user, userID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "User tidak ditemukan"})
		return
	}

	var account models.Account
	if err := h.db.Where("user_id = ?", userID).First(&account).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "message": "Akun tidak ditemukan"})
		return
	}

	var req struct {
		CartIDs []int   `json:"cart_ids" binding:"required"`
		Amount  float64 `json:"amount" binding:"required,gt=0"` // Amount is required from UI for quick validation
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "Request tidak valid"})
		return
	}

	// Cek saldo
	if account.Balance < req.Amount {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":    false,
			"message":    "Saldo tidak cukup",
			"error_code": "INSUFFICIENT_BALANCE",
		})
		return
	}

	// Execute checkout on Bag Store
	firebaseUID := user.Email
	if firebaseUID == "" {
		firebaseUID = user.FirebaseUID
	}

	bagStoreReq := map[string]interface{}{
		"user_id":        firebaseUID,
		"cart_ids":       req.CartIDs,
		"payment_method": "emoney",
	}
	bagStoreBody, _ := json.Marshal(bagStoreReq)
	
	resp, err := http.Post("http://localhost:8080/v1/internal/cart/checkout", "application/json", bytes.NewBuffer(bagStoreBody))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "Gagal menghubungi Bag Store"})
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		var result map[string]interface{}
		json.Unmarshal(body, &result)
		c.JSON(resp.StatusCode, result)
		return
	}

	// If successful, deduct balance
	var trx models.Transaction
	err = h.db.Transaction(func(tx *gorm.DB) error {
		balanceBefore := account.Balance
		account.Balance -= req.Amount

		if err := tx.Save(&account).Error; err != nil {
			return err
		}

		trx = models.Transaction{
			AccountID:     account.ID,
			Amount:        req.Amount,
			Type:          "debit",
			Description:   "Pembayaran Bag Store Checkout",
			BalanceBefore: balanceBefore,
			BalanceAfter:  account.Balance,
		}
		return tx.Create(&trx).Error
	})

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "Pembayaran Bag Store sukses tapi gagal potong saldo (hubungi admin)"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Checkout Bag Store berhasil",
		"data": gin.H{
			"transaction_id": trx.ID,
			"amount":         req.Amount,
			"balance":        account.Balance,
			"created_at":     trx.CreatedAt.In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02T15:04:05+07:00"),
		},
	})
}
