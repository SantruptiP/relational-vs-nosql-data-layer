package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/gin-gonic/gin"
	_ "github.com/go-sql-driver/mysql"
)

// ============================================================================
// Models
// ============================================================================

type Product struct {
	ProductID    int    `json:"product_id"`
	SKU          string `json:"sku"`
	Manufacturer string `json:"manufacturer"`
	CategoryID   int    `json:"category_id"`
	Weight       int    `json:"weight"`
	SomeOtherID  int    `json:"some_other_id"`
}

type CartItem struct {
	ProductID int `json:"product_id"`
	Quantity  int `json:"quantity"`
}

type ShoppingCart struct {
	ShoppingCartID int        `json:"shopping_cart_id"`
	CustomerID     int        `json:"customer_id"`
	Items          []CartItem `json:"items"`
	CreatedAt      string     `json:"created_at,omitempty"`
}

type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
	Details string `json:"details,omitempty"`
}

// ============================================================================
// In-Memory Product Store (from HW5)
// ============================================================================

var (
	productStore = make(map[int]Product)
	productMu    sync.RWMutex
)

// ============================================================================
// MySQL Backend
// ============================================================================

var mysqlDB *sql.DB

func initMySQL() {
	host := os.Getenv("DB_HOST")
	user := os.Getenv("DB_USER")
	pass := os.Getenv("DB_PASS")
	name := os.Getenv("DB_NAME")

	if host == "" || user == "" || pass == "" || name == "" {
		log.Println("MySQL env vars not set, skipping MySQL init")
		return
	}

	// Remove port from host if already included, then add it back
	dbHost := strings.TrimSuffix(host, ":3306")
	dsn := fmt.Sprintf("%s:%s@tcp(%s:3306)/%s?parseTime=true&timeout=10s&readTimeout=10s&writeTimeout=10s",
		user, pass, dbHost, name)

	var err error
	mysqlDB, err = sql.Open("mysql", dsn)
	if err != nil {
		log.Fatalf("Failed to open MySQL connection: %v", err)
	}

	// Connection pool settings
	mysqlDB.SetMaxOpenConns(25)
	mysqlDB.SetMaxIdleConns(10)
	mysqlDB.SetConnMaxLifetime(5 * time.Minute)

	// Wait for MySQL to be ready (RDS can take a moment)
	for i := 0; i < 30; i++ {
		err = mysqlDB.Ping()
		if err == nil {
			break
		}
		log.Printf("Waiting for MySQL (attempt %d/30): %v", i+1, err)
		time.Sleep(2 * time.Second)
	}
	if err != nil {
		log.Fatalf("Could not connect to MySQL after 30 attempts: %v", err)
	}
	log.Println("Connected to MySQL successfully")

	// Auto-create tables
	createTables()
}

func createTables() {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS shopping_carts (
			shopping_cart_id INT AUTO_INCREMENT PRIMARY KEY,
			customer_id INT NOT NULL,
			created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			INDEX idx_customer_id (customer_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,

		`CREATE TABLE IF NOT EXISTS cart_items (
			id INT AUTO_INCREMENT PRIMARY KEY,
			shopping_cart_id INT NOT NULL,
			product_id INT NOT NULL,
			quantity INT NOT NULL DEFAULT 1,
			added_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (shopping_cart_id) REFERENCES shopping_carts(shopping_cart_id) ON DELETE CASCADE,
			UNIQUE KEY uq_cart_product (shopping_cart_id, product_id),
			INDEX idx_cart_id (shopping_cart_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	}

	for _, q := range queries {
		if _, err := mysqlDB.Exec(q); err != nil {
			log.Fatalf("Failed to create table: %v", err)
		}
	}
	log.Println("MySQL tables created/verified successfully")
}

// MySQL Handlers

func mysqlCreateCart(c *gin.Context) {
	var req struct {
		CustomerID int `json:"customer_id" binding:"required,min=1"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error:   "INVALID_INPUT",
			Message: "Invalid input data",
			Details: "customer_id is required and must be a positive integer",
		})
		return
	}

	result, err := mysqlDB.Exec("INSERT INTO shopping_carts (customer_id) VALUES (?)", req.CustomerID)
	if err != nil {
		log.Printf("MySQL insert error: %v", err)
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error:   "DATABASE_ERROR",
			Message: "Failed to create shopping cart",
		})
		return
	}

	id, _ := result.LastInsertId()
	c.JSON(http.StatusCreated, gin.H{"shopping_cart_id": int(id)})
}

func mysqlGetCart(c *gin.Context) {
	idStr := c.Param("id")
	cartID, err := strconv.Atoi(idStr)
	if err != nil || cartID < 1 {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error:   "INVALID_INPUT",
			Message: "Invalid cart ID",
			Details: "Cart ID must be a positive integer",
		})
		return
	}

	// Get cart info
	var cart ShoppingCart
	err = mysqlDB.QueryRow("SELECT shopping_cart_id, customer_id, created_at FROM shopping_carts WHERE shopping_cart_id = ?", cartID).
		Scan(&cart.ShoppingCartID, &cart.CustomerID, &cart.CreatedAt)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, ErrorResponse{
			Error:   "NOT_FOUND",
			Message: "Shopping cart not found",
		})
		return
	}
	if err != nil {
		log.Printf("MySQL query error: %v", err)
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error:   "DATABASE_ERROR",
			Message: "Failed to retrieve shopping cart",
		})
		return
	}

	// Get cart items
	rows, err := mysqlDB.Query("SELECT product_id, quantity FROM cart_items WHERE shopping_cart_id = ?", cartID)
	if err != nil {
		log.Printf("MySQL query error: %v", err)
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error:   "DATABASE_ERROR",
			Message: "Failed to retrieve cart items",
		})
		return
	}
	defer rows.Close()

	cart.Items = []CartItem{} // ensure non-nil slice for JSON
	for rows.Next() {
		var item CartItem
		if err := rows.Scan(&item.ProductID, &item.Quantity); err != nil {
			log.Printf("MySQL scan error: %v", err)
			continue
		}
		cart.Items = append(cart.Items, item)
	}

	c.JSON(http.StatusOK, cart)
}

func mysqlAddItems(c *gin.Context) {
	idStr := c.Param("id")
	cartID, err := strconv.Atoi(idStr)
	if err != nil || cartID < 1 {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error:   "INVALID_INPUT",
			Message: "Invalid cart ID",
			Details: "Cart ID must be a positive integer",
		})
		return
	}

	var req struct {
		ProductID int `json:"product_id" binding:"required,min=1"`
		Quantity  int `json:"quantity" binding:"required,min=1"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error:   "INVALID_INPUT",
			Message: "Invalid input data",
			Details: "product_id and quantity are required positive integers",
		})
		return
	}

	// Check cart exists
	var exists int
	err = mysqlDB.QueryRow("SELECT 1 FROM shopping_carts WHERE shopping_cart_id = ?", cartID).Scan(&exists)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, ErrorResponse{
			Error:   "NOT_FOUND",
			Message: "Shopping cart not found",
		})
		return
	}
	if err != nil {
		log.Printf("MySQL query error: %v", err)
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error:   "DATABASE_ERROR",
			Message: "Failed to check shopping cart",
		})
		return
	}

	// Insert or update (upsert) the item
	_, err = mysqlDB.Exec(
		`INSERT INTO cart_items (shopping_cart_id, product_id, quantity) VALUES (?, ?, ?)
		 ON DUPLICATE KEY UPDATE quantity = quantity + VALUES(quantity)`,
		cartID, req.ProductID, req.Quantity,
	)
	if err != nil {
		log.Printf("MySQL upsert error: %v", err)
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error:   "DATABASE_ERROR",
			Message: "Failed to add item to cart",
		})
		return
	}

	c.Status(http.StatusNoContent)
}

// ============================================================================
// DynamoDB Backend
// ============================================================================

var dynamoClient *dynamodb.Client
var dynamoTableName string

func initDynamoDB() {
	tableName := os.Getenv("DYNAMO_TABLE")
	if tableName == "" {
		log.Println("DYNAMO_TABLE not set, skipping DynamoDB init")
		return
	}
	dynamoTableName = tableName

	region := os.Getenv("AWS_REGION")
	if region == "" {
		region = "us-east-1"
	}

	cfg, err := config.LoadDefaultConfig(context.TODO(), config.WithRegion(region))
	if err != nil {
		log.Fatalf("Failed to load AWS config: %v", err)
	}

	dynamoClient = dynamodb.NewFromConfig(cfg)
	log.Printf("DynamoDB client initialized for table: %s", dynamoTableName)
}

// getNextCartID uses an atomic counter in DynamoDB to generate sequential IDs
func getNextCartID() (int, error) {
	result, err := dynamoClient.UpdateItem(context.TODO(), &dynamodb.UpdateItemInput{
		TableName: aws.String(dynamoTableName),
		Key: map[string]types.AttributeValue{
			"cart_id": &types.AttributeValueMemberS{Value: "__counter__"},
		},
		UpdateExpression: aws.String("SET current_id = if_not_exists(current_id, :zero) + :inc"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":zero": &types.AttributeValueMemberN{Value: "0"},
			":inc":  &types.AttributeValueMemberN{Value: "1"},
		},
		ReturnValues: "UPDATED_NEW",
	})
	if err != nil {
		return 0, err
	}

	idAttr := result.Attributes["current_id"].(*types.AttributeValueMemberN)
	id, _ := strconv.Atoi(idAttr.Value)
	return id, nil
}

// DynamoDB Handlers

func dynamoCreateCart(c *gin.Context) {
	var req struct {
		CustomerID int `json:"customer_id" binding:"required,min=1"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error:   "INVALID_INPUT",
			Message: "Invalid input data",
			Details: "customer_id is required and must be a positive integer",
		})
		return
	}

	cartID, err := getNextCartID()
	if err != nil {
		log.Printf("DynamoDB counter error: %v", err)
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error:   "DATABASE_ERROR",
			Message: "Failed to generate cart ID",
		})
		return
	}

	now := time.Now().UTC().Format(time.RFC3339)

	_, err = dynamoClient.PutItem(context.TODO(), &dynamodb.PutItemInput{
		TableName: aws.String(dynamoTableName),
		Item: map[string]types.AttributeValue{
			"cart_id":     &types.AttributeValueMemberS{Value: strconv.Itoa(cartID)},
			"customer_id": &types.AttributeValueMemberN{Value: strconv.Itoa(req.CustomerID)},
			"items":       &types.AttributeValueMemberL{Value: []types.AttributeValue{}},
			"created_at":  &types.AttributeValueMemberS{Value: now},
		},
	})
	if err != nil {
		log.Printf("DynamoDB PutItem error: %v", err)
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error:   "DATABASE_ERROR",
			Message: "Failed to create shopping cart",
		})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"shopping_cart_id": cartID})
}

func dynamoGetCart(c *gin.Context) {
	idStr := c.Param("id")
	cartID, err := strconv.Atoi(idStr)
	if err != nil || cartID < 1 {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error:   "INVALID_INPUT",
			Message: "Invalid cart ID",
			Details: "Cart ID must be a positive integer",
		})
		return
	}

	result, err := dynamoClient.GetItem(context.TODO(), &dynamodb.GetItemInput{
		TableName: aws.String(dynamoTableName),
		Key: map[string]types.AttributeValue{
			"cart_id": &types.AttributeValueMemberS{Value: strconv.Itoa(cartID)},
		},
		ConsistentRead: aws.Bool(true), // Strong consistency for fair comparison
	})
	if err != nil {
		log.Printf("DynamoDB GetItem error: %v", err)
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error:   "DATABASE_ERROR",
			Message: "Failed to retrieve shopping cart",
		})
		return
	}

	if result.Item == nil {
		c.JSON(http.StatusNotFound, ErrorResponse{
			Error:   "NOT_FOUND",
			Message: "Shopping cart not found",
		})
		return
	}

	// Parse response
	cart := ShoppingCart{
		ShoppingCartID: cartID,
		Items:          []CartItem{},
	}

	if v, ok := result.Item["customer_id"].(*types.AttributeValueMemberN); ok {
		cart.CustomerID, _ = strconv.Atoi(v.Value)
	}
	if v, ok := result.Item["created_at"].(*types.AttributeValueMemberS); ok {
		cart.CreatedAt = v.Value
	}

	if itemsList, ok := result.Item["items"].(*types.AttributeValueMemberL); ok {
		for _, item := range itemsList.Value {
			if m, ok := item.(*types.AttributeValueMemberM); ok {
				ci := CartItem{}
				if pid, ok := m.Value["product_id"].(*types.AttributeValueMemberN); ok {
					ci.ProductID, _ = strconv.Atoi(pid.Value)
				}
				if qty, ok := m.Value["quantity"].(*types.AttributeValueMemberN); ok {
					ci.Quantity, _ = strconv.Atoi(qty.Value)
				}
				cart.Items = append(cart.Items, ci)
			}
		}
	}

	c.JSON(http.StatusOK, cart)
}

func dynamoAddItems(c *gin.Context) {
	idStr := c.Param("id")
	cartID, err := strconv.Atoi(idStr)
	if err != nil || cartID < 1 {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error:   "INVALID_INPUT",
			Message: "Invalid cart ID",
			Details: "Cart ID must be a positive integer",
		})
		return
	}

	var req struct {
		ProductID int `json:"product_id" binding:"required,min=1"`
		Quantity  int `json:"quantity" binding:"required,min=1"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error:   "INVALID_INPUT",
			Message: "Invalid input data",
			Details: "product_id and quantity are required positive integers",
		})
		return
	}

	// First, get the current cart to check existence and find if product already exists
	getResult, err := dynamoClient.GetItem(context.TODO(), &dynamodb.GetItemInput{
		TableName: aws.String(dynamoTableName),
		Key: map[string]types.AttributeValue{
			"cart_id": &types.AttributeValueMemberS{Value: strconv.Itoa(cartID)},
		},
		ConsistentRead: aws.Bool(true),
	})
	if err != nil {
		log.Printf("DynamoDB GetItem error: %v", err)
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error:   "DATABASE_ERROR",
			Message: "Failed to check shopping cart",
		})
		return
	}
	if getResult.Item == nil {
		c.JSON(http.StatusNotFound, ErrorResponse{
			Error:   "NOT_FOUND",
			Message: "Shopping cart not found",
		})
		return
	}

	// Check if product already exists in cart, if so update quantity
	existingItems := []types.AttributeValue{}
	productFound := false
	if itemsList, ok := getResult.Item["items"].(*types.AttributeValueMemberL); ok {
		for _, item := range itemsList.Value {
			if m, ok := item.(*types.AttributeValueMemberM); ok {
				if pid, ok := m.Value["product_id"].(*types.AttributeValueMemberN); ok {
					existingPID, _ := strconv.Atoi(pid.Value)
					if existingPID == req.ProductID {
						// Update quantity
						existingQty := 0
						if qty, ok := m.Value["quantity"].(*types.AttributeValueMemberN); ok {
							existingQty, _ = strconv.Atoi(qty.Value)
						}
						newQty := existingQty + req.Quantity
						updatedItem := &types.AttributeValueMemberM{
							Value: map[string]types.AttributeValue{
								"product_id": &types.AttributeValueMemberN{Value: strconv.Itoa(req.ProductID)},
								"quantity":   &types.AttributeValueMemberN{Value: strconv.Itoa(newQty)},
							},
						}
						existingItems = append(existingItems, updatedItem)
						productFound = true
						continue
					}
				}
			}
			existingItems = append(existingItems, item)
		}
	}

	if !productFound {
		// Append new item
		newItem := &types.AttributeValueMemberM{
			Value: map[string]types.AttributeValue{
				"product_id": &types.AttributeValueMemberN{Value: strconv.Itoa(req.ProductID)},
				"quantity":   &types.AttributeValueMemberN{Value: strconv.Itoa(req.Quantity)},
			},
		}
		existingItems = append(existingItems, newItem)
	}

	// Write back the full items list
	_, err = dynamoClient.UpdateItem(context.TODO(), &dynamodb.UpdateItemInput{
		TableName: aws.String(dynamoTableName),
		Key: map[string]types.AttributeValue{
			"cart_id": &types.AttributeValueMemberS{Value: strconv.Itoa(cartID)},
		},
		UpdateExpression: aws.String("SET #items = :items"),
		ExpressionAttributeNames: map[string]string{
			"#items": "items",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":items": &types.AttributeValueMemberL{Value: existingItems},
		},
	})
	if err != nil {
		log.Printf("DynamoDB UpdateItem error: %v", err)
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error:   "DATABASE_ERROR",
			Message: "Failed to add item to cart",
		})
		return
	}

	c.Status(http.StatusNoContent)
}

// ============================================================================
// Product Handlers (from HW5 - in-memory)
// ============================================================================

func getProduct(c *gin.Context) {
	idStr := c.Param("productId")
	productID, err := strconv.Atoi(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error:   "INVALID_INPUT",
			Message: "Invalid product ID",
			Details: "productId must be a positive integer",
		})
		return
	}

	productMu.RLock()
	product, exists := productStore[productID]
	productMu.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, ErrorResponse{
			Error:   "NOT_FOUND",
			Message: "Product not found",
		})
		return
	}

	c.JSON(http.StatusOK, product)
}

func addProductDetails(c *gin.Context) {
	idStr := c.Param("productId")
	pathID, err := strconv.Atoi(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error:   "INVALID_INPUT",
			Message: "Invalid product ID",
			Details: "productId must be a positive integer",
		})
		return
	}

	var product Product
	if err := c.ShouldBindJSON(&product); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error:   "INVALID_INPUT",
			Message: "Invalid input data",
		})
		return
	}

	// Validate body product_id matches path
	if product.ProductID != pathID {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error:   "INVALID_INPUT",
			Message: "Product ID in body does not match URL",
			Details: "Body product_id must equal the path productId",
		})
		return
	}

	// Validate fields
	if product.SKU == "" || len(product.SKU) > 100 {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error:   "INVALID_INPUT",
			Message: "Invalid SKU",
			Details: "sku must be between 1 and 100 characters",
		})
		return
	}
	if product.Manufacturer == "" || len(product.Manufacturer) > 200 {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error:   "INVALID_INPUT",
			Message: "Invalid manufacturer",
			Details: "manufacturer must be between 1 and 200 characters",
		})
		return
	}
	if product.CategoryID < 1 {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error:   "INVALID_INPUT",
			Message: "Invalid category ID",
			Details: "category_id must be a positive integer",
		})
		return
	}
	if product.Weight < 0 {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error:   "INVALID_INPUT",
			Message: "Invalid weight",
			Details: "weight must be non-negative",
		})
		return
	}
	if product.SomeOtherID < 1 {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error:   "INVALID_INPUT",
			Message: "Invalid some_other_id",
			Details: "some_other_id must be a positive integer",
		})
		return
	}

	productMu.Lock()
	productStore[pathID] = product
	productMu.Unlock()

	c.Status(http.StatusNoContent)
}

// ============================================================================
// Health Check
// ============================================================================

func healthCheck(c *gin.Context) {
	status := gin.H{
		"status":  "healthy",
		"backend": os.Getenv("DB_BACKEND"),
	}

	backend := os.Getenv("DB_BACKEND")
	if backend == "mysql" && mysqlDB != nil {
		if err := mysqlDB.Ping(); err != nil {
			status["mysql"] = "unhealthy"
		} else {
			status["mysql"] = "healthy"
		}
	}
	if backend == "dynamodb" && dynamoClient != nil {
		status["dynamodb"] = "initialized"
	}

	c.JSON(http.StatusOK, status)
}

// ============================================================================
// Main
// ============================================================================

func main() {
	backend := os.Getenv("DB_BACKEND") // "mysql" or "dynamodb"
	if backend == "" {
		backend = "mysql" // default
	}
	log.Printf("Starting server with backend: %s", backend)

	// Initialize the chosen backend
	switch backend {
	case "mysql":
		initMySQL()
	case "dynamodb":
		initDynamoDB()
	default:
		log.Fatalf("Unknown DB_BACKEND: %s (must be 'mysql' or 'dynamodb')", backend)
	}

	router := gin.Default()

	// Health check
	router.GET("/health", healthCheck)

	// Product endpoints (HW5 - always available, in-memory)
	router.GET("/products/:productId", getProduct)
	router.POST("/products/:productId/details", addProductDetails)

	// Shopping Cart endpoints - route to the correct backend
	switch backend {
	case "mysql":
		router.POST("/shopping-carts", mysqlCreateCart)
		router.GET("/shopping-carts/:id", mysqlGetCart)
		router.POST("/shopping-carts/:id/items", mysqlAddItems)
	case "dynamodb":
		router.POST("/shopping-carts", dynamoCreateCart)
		router.GET("/shopping-carts/:id", dynamoGetCart)
		router.POST("/shopping-carts/:id/items", dynamoAddItems)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("Server starting on :%s", port)
	router.Run(":" + port)
}

// Ensure json import is used (for potential future use)
var _ = json.Marshal
