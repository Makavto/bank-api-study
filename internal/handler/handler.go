package handler

import (
	"bank-api/internal/middleware"
	"bank-api/internal/service"
	"encoding/json"
	"github.com/gorilla/mux"
	"net/http"
	"strconv"
)

type H struct{ S *service.Service }

func New(s *service.Service) *H { return &H{s} }
func write(w http.ResponseWriter, c int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(c)
	json.NewEncoder(w).Encode(v)
}
func bad(w http.ResponseWriter, e error) { write(w, 400, map[string]string{"error": e.Error()}) }
func (h *H) Register(w http.ResponseWriter, r *http.Request) {
	var q struct{ Email, Username, Password string }
	if json.NewDecoder(r.Body).Decode(&q) != nil {
		bad(w, err("invalid JSON"))
		return
	}
	id, e := h.S.Register(r.Context(), q.Email, q.Username, q.Password)
	if e != nil {
		bad(w, e)
		return
	}
	write(w, 201, map[string]any{"id": id})
}
func (h *H) Login(w http.ResponseWriter, r *http.Request) {
	var q struct{ Login, Password string }
	if json.NewDecoder(r.Body).Decode(&q) != nil {
		bad(w, err("invalid JSON"))
		return
	}
	t, e := h.S.Login(r.Context(), q.Login, q.Password)
	if e != nil {
		write(w, 401, map[string]string{"error": e.Error()})
		return
	}
	write(w, 200, map[string]string{"token": t})
}
func (h *H) CreateAccount(w http.ResponseWriter, r *http.Request) {
	a, e := h.S.CreateAccount(r.Context(), middleware.UserID(r))
	if e != nil {
		bad(w, e)
		return
	}
	write(w, 201, a)
}
func (h *H) Accounts(w http.ResponseWriter, r *http.Request) {
	a, e := h.S.R.ListAccounts(r.Context(), middleware.UserID(r))
	if e != nil {
		bad(w, e)
		return
	}
	write(w, 200, a)
}
func (h *H) Deposit(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(mux.Vars(r)["id"], 10, 64)
	var q struct{ Amount float64 }
	json.NewDecoder(r.Body).Decode(&q)
	b, e := h.S.Deposit(r.Context(), middleware.UserID(r), id, q.Amount)
	if e != nil {
		bad(w, e)
		return
	}
	write(w, 200, map[string]float64{"balance": b})
}
func (h *H) Transfer(w http.ResponseWriter, r *http.Request) {
	var q struct {
		FromAccountID, ToAccountID int64
		Amount                     float64
	}
	json.NewDecoder(r.Body).Decode(&q)
	e := h.S.Transfer(r.Context(), middleware.UserID(r), q.FromAccountID, q.ToAccountID, q.Amount)
	if e != nil {
		bad(w, e)
		return
	}
	write(w, 200, map[string]string{"status": "ok"})
}
func (h *H) CreateCard(w http.ResponseWriter, r *http.Request) {
	var q struct{ AccountID int64 }
	json.NewDecoder(r.Body).Decode(&q)
	c, cvv, e := h.S.CreateCard(r.Context(), middleware.UserID(r), q.AccountID)
	if e != nil {
		bad(w, e)
		return
	}
	write(w, 201, map[string]any{"card": c, "cvv": cvv, "warning": "CVV is shown only once"})
}
func (h *H) Cards(w http.ResponseWriter, r *http.Request) {
	c, e := h.S.R.ListCards(r.Context(), middleware.UserID(r))
	if e != nil {
		bad(w, e)
		return
	}
	write(w, 200, c)
}
func (h *H) CardPay(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(mux.Vars(r)["id"], 10, 64)
	var q struct{ Amount float64 }
	json.NewDecoder(r.Body).Decode(&q)
	e := h.S.R.CardPayment(r.Context(), middleware.UserID(r), id, q.Amount)
	if e != nil {
		bad(w, e)
		return
	}
	email, _ := h.S.R.GetUserEmail(r.Context(), middleware.UserID(r))
	_ = h.S.SendEmail(email, "Payment completed", "<h1>Payment completed</h1>")
	write(w, 200, map[string]string{"status": "paid"})
}
func (h *H) Credit(w http.ResponseWriter, r *http.Request) {
	var q struct {
		AccountID int64
		Principal float64
		Months    int
	}
	json.NewDecoder(r.Body).Decode(&q)
	v, e := h.S.CreateCredit(r.Context(), middleware.UserID(r), q.AccountID, q.Principal, q.Months)
	if e != nil {
		bad(w, e)
		return
	}
	write(w, 201, v)
}
func (h *H) Schedule(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(mux.Vars(r)["creditId"], 10, 64)
	v, e := h.S.R.Schedule(r.Context(), middleware.UserID(r), id)
	if e != nil {
		bad(w, e)
		return
	}
	write(w, 200, v)
}
func (h *H) Analytics(w http.ResponseWriter, r *http.Request) {
	v, e := h.S.R.Analytics(r.Context(), middleware.UserID(r))
	if e != nil {
		bad(w, e)
		return
	}
	write(w, 200, v)
}
func (h *H) Predict(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(mux.Vars(r)["accountId"], 10, 64)
	d, _ := strconv.Atoi(r.URL.Query().Get("days"))
	if d < 1 || d > 365 {
		bad(w, err("days must be 1..365"))
		return
	}
	v, e := h.S.R.Predict(r.Context(), middleware.UserID(r), id, d)
	if e != nil {
		bad(w, e)
		return
	}
	write(w, 200, map[string]any{"days": d, "predicted_balance": v})
}
func (h *H) CBR(w http.ResponseWriter, r *http.Request) {
	v, e := h.S.CBRRate(r.Context())
	if e != nil {
		bad(w, e)
		return
	}
	write(w, 200, map[string]float64{"bank_credit_rate": v})
}

type strErr string

func (e strErr) Error() string { return string(e) }
func err(s string) error       { return strErr(s) }
