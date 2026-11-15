package print

import "time"

type Product struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	Binding        string `json:"binding"`
	Size           string `json:"size"`
	Paper          string `json:"paper"`
	Cover          string `json:"cover"`
	BasePriceCents int64  `json:"basePriceCents"`
	PerPageCents   int64  `json:"perPageCents"`
	MinPages       int    `json:"minPages"`
	MaxPages       int    `json:"maxPages"`
	ProductionDays int    `json:"productionDays"`
	Enabled        bool   `json:"enabled"`
}

type Address struct {
	ID         string    `json:"id"`
	UserID     string    `json:"userId"`
	Recipient  string    `json:"recipient"`
	Phone      string    `json:"phone"`
	Province   string    `json:"province"`
	City       string    `json:"city"`
	District   string    `json:"district"`
	Detail     string    `json:"detail"`
	PostalCode string    `json:"postalCode,omitempty"`
	IsDefault  bool      `json:"isDefault"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type AddressInput struct {
	Recipient  string `json:"recipient"`
	Phone      string `json:"phone"`
	Province   string `json:"province"`
	City       string `json:"city"`
	District   string `json:"district"`
	Detail     string `json:"detail"`
	PostalCode string `json:"postalCode"`
	IsDefault  bool   `json:"isDefault"`
}

type Quote struct {
	WorkID          string    `json:"workId"`
	ProductID       string    `json:"productId"`
	Title           string    `json:"title"`
	PageCount       int       `json:"pageCount"`
	Copies          int       `json:"copies"`
	UnitPriceCents  int64     `json:"unitPriceCents"`
	SubtotalCents   int64     `json:"subtotalCents"`
	ShippingCents   int64     `json:"shippingCents"`
	TotalCents      int64     `json:"totalCents"`
	Currency        string    `json:"currency"`
	EstimatedShipAt time.Time `json:"estimatedShipAt"`
	Product         Product   `json:"product"`
}

type QuoteInput struct {
	ProductID string `json:"productId"`
	Copies    int    `json:"copies"`
}

type CreateOrderInput struct {
	WorkID     string `json:"workId"`
	ProductID  string `json:"productId"`
	AddressID  string `json:"addressId"`
	Copies     int    `json:"copies"`
	RequestKey string `json:"requestKey,omitempty"`
	RequestID  string `json:"-"`
}

type Order struct {
	ID              string     `json:"id"`
	BillingOrderID  string     `json:"billingOrderId"`
	RequestKey      string     `json:"requestKey,omitempty"`
	UserID          string     `json:"userId"`
	WorkID          string     `json:"workId"`
	PublicationID   string     `json:"publicationId"`
	ProductID       string     `json:"productId"`
	ProductName     string     `json:"productName"`
	Title           string     `json:"title"`
	CoverURL        string     `json:"coverUrl"`
	AddressID       string     `json:"addressId"`
	Recipient       string     `json:"recipient"`
	Phone           string     `json:"phone"`
	AddressText     string     `json:"addressText"`
	Copies          int        `json:"copies"`
	PageCount       int        `json:"pageCount"`
	AmountCents     int64      `json:"amountCents"`
	Status          string     `json:"status"`
	TrackingCompany string     `json:"trackingCompany,omitempty"`
	TrackingNo      string     `json:"trackingNo,omitempty"`
	PaidAt          *time.Time `json:"paidAt,omitempty"`
	ProductionAt    *time.Time `json:"productionAt,omitempty"`
	ShippedAt       *time.Time `json:"shippedAt,omitempty"`
	CompletedAt     *time.Time `json:"completedAt,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}
