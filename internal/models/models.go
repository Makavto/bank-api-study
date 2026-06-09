package models

import "time"

type User struct {
	ID           int64     `json:"id"`
	Email        string    `json:"email"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}
type Account struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Number    string    `json:"number"`
	Balance   float64   `json:"balance"`
	Currency  string    `json:"currency"`
	CreatedAt time.Time `json:"created_at"`
}
type Card struct {
	ID        int64     `json:"id"`
	AccountID int64     `json:"account_id"`
	Number    string    `json:"number"`
	Expiry    string    `json:"expiry"`
	CreatedAt time.Time `json:"created_at"`
}
type Transaction struct {
	ID          int64     `json:"id"`
	Type        string    `json:"type"`
	Amount      float64   `json:"amount"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
}
type Credit struct {
	ID                                               int64 `json:"id"`
	AccountID                                        int64 `json:"account_id"`
	Principal, AnnualRate, MonthlyPayment, Remaining float64
	Months                                           int
	Status                                           string
	CreatedAt                                        time.Time
}
type Payment struct {
	ID, CreditID int64
	DueDate      time.Time
	Amount       float64
	Status       string
	PaidAt       *time.Time
}
type Analytics struct {
	Income                float64 `json:"income"`
	Expense               float64 `json:"expense"`
	CreditRemaining       float64 `json:"credit_remaining"`
	MonthlyCreditPayments float64 `json:"monthly_credit_payments"`
}
