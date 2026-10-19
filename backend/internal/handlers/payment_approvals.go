package handlers

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/king-of-cards/finance-project/internal/db"
)

// ---- ASSUMPTION 1: how to get the logged-in user's name ----
// Change the keys to whatever your middleware/auth.go sets with c.Set(...).
func paymentActor(c *gin.Context) string {
	for _, key := range []string{"username", "email", "user_email", "user_id"} {
		if v, ok := c.Get(key); ok {
			if s, ok := v.(string); ok && s != "" {
				return s
			}
			if n, ok := v.(int); ok {
				return strconv.Itoa(n)
			}
		}
	}
	return "unknown"
}

func paymentID(c *gin.Context) (int, bool) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid invoice id"})
		return 0, false
	}
	return id, true
}

func paymentError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, db.ErrPaymentInvoiceNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, db.ErrAlreadyApproved),
		errors.Is(err, db.ErrAlreadyPaid),
		errors.Is(err, db.ErrNotApproved),
		errors.Is(err, db.ErrApprovalStale):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, db.ErrNotAllVerified),
		errors.Is(err, db.ErrCannotApprove):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
	case errors.Is(err, db.ErrAlreadyApproved),
		errors.Is(err, db.ErrAlreadyPaid),
		errors.Is(err, db.ErrNotApproved),
		errors.Is(err, db.ErrNothingToPay),
		errors.Is(err, db.ErrApprovalStale):
	default:
		log.Printf("payment approvals: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
	}
}

// GET /payment-approvals?status=&search=&vendorId=&from=&to=&page=&limit=
func GetPaymentApprovals(pool *pgxpool.Pool) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
		limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
		if page < 1 {
			page = 1
		}
		if limit < 1 || limit > 100 {
			limit = 10
		}

		filters := db.PaymentFilters{
			Status:   c.Query("status"),
			Supplier: c.Query("vendorId"), // frontend's existing filter name
			From:     c.Query("from"),
			To:       c.Query("to"),
			Search:   strings.TrimSpace(c.Query("search")),
		}

		res, err := db.GetPaymentInvoices(c.Request.Context(), pool, filters, page, limit)
		if err != nil {
			paymentError(c, err)
			return
		}
		c.JSON(http.StatusOK, res)
	}
}

// GET /payment-approvals/:id
func GetPaymentApprovalDetail(pool *pgxpool.Pool) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := paymentID(c)
		if !ok {
			return
		}
		d, err := db.GetPaymentInvoiceDetail(c.Request.Context(), pool, id)
		if err != nil {
			paymentError(c, err)
			return
		}
		c.JSON(http.StatusOK, d)
	}
}

type approvePaymentRequest struct {
	VerifiedLineItemIDs []int   `json:"verifiedLineItemIds"`
	Comment             *string `json:"comment"`
	DueDate             *string `json:"dueDate"` // YYYY-MM-DD, optional
}

func blankToNil(s *string) *string {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil
	}
	t := strings.TrimSpace(*s)
	return &t
}

// POST /payment-approvals/:id/approve
func ApprovePaymentApproval(pool *pgxpool.Pool) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := paymentID(c)
		if !ok {
			return
		}
		var req approvePaymentRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
			return
		}
		req.Comment = blankToNil(req.Comment)
		req.DueDate = blankToNil(req.DueDate)
		if req.DueDate != nil {
			if _, err := time.Parse("2006-01-02", *req.DueDate); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "dueDate must be YYYY-MM-DD"})
				return
			}
		}

		d, err := db.ApprovePayment(c.Request.Context(), pool, id,
			req.VerifiedLineItemIDs, paymentActor(c), req.Comment, req.DueDate)
		if err != nil {
			paymentError(c, err)
			return
		}
		c.JSON(http.StatusOK, d)
	}
}

type markPaidRequest struct {
	Comment *string `json:"comment"`
}

// POST /payment-approvals/:id/mark-paid
func MarkPaymentApprovalPaid(pool *pgxpool.Pool) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := paymentID(c)
		if !ok {
			return
		}
		var req markPaidRequest
		_ = c.ShouldBindJSON(&req) // body is optional
		req.Comment = blankToNil(req.Comment)

		d, err := db.MarkPaymentPaid(c.Request.Context(), pool, id, paymentActor(c), req.Comment)
		if err != nil {
			paymentError(c, err)
			return
		}
		c.JSON(http.StatusOK, d)
	}
}
