package handlers

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/king-of-cards/finance-project/internal/db"
)

type SalesPurchaseHandler struct {
	Pool *pgxpool.Pool
}

func NewSalesPurchaseHandler(pool *pgxpool.Pool) *SalesPurchaseHandler {
	return &SalesPurchaseHandler{Pool: pool}
}

func parsePageLimit(c *gin.Context) (int, int) {
	page, limit := 1, 10
	if p, err := strconv.Atoi(c.Query("page")); err == nil && p >= 1 {
		page = p
	}
	if l, err := strconv.Atoi(c.Query("limit")); err == nil && l >= 1 && l <= 100 {
		limit = l
	}
	return page, limit
}

func validDateParam(s string) bool {
	if s == "" {
		return true
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func (h *SalesPurchaseHandler) GetSalesData(c *gin.Context) {
	from, to := c.Query("from"), c.Query("to")
	if !validDateParam(from) || !validDateParam(to) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "from/to must be YYYY-MM-DD"})
		return
	}

	page, limit := parsePageLimit(c)

	result, err := db.GetSalesData(c.Request.Context(), h.Pool, db.SalesDataFilters{
		Supplier: c.Query("supplier"),
		From:     from,
		To:       to,
		Search:   c.Query("search"),
	}, page, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch sales data"})
		return
	}

	c.JSON(http.StatusOK, result)
}

func (h *SalesPurchaseHandler) GetPurchaseData(c *gin.Context) {
	from, to := c.Query("from"), c.Query("to")
	if !validDateParam(from) || !validDateParam(to) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "from/to must be YYYY-MM-DD"})
		return
	}

	var salesID *int
	if s := c.Query("salesId"); s != "" {
		v, err := strconv.Atoi(s)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "salesId must be a number"})
			return
		}
		salesID = &v
	}

	page, limit := parsePageLimit(c)

	result, err := db.GetPurchaseData(c.Request.Context(), h.Pool, db.PurchaseDataFilters{
		Supplier: c.Query("supplier"),
		From:     from,
		To:       to,
		Search:   c.Query("search"),
		SalesID:  salesID,
	}, page, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch purchase data"})
		return
	}

	c.JSON(http.StatusOK, result)
}
