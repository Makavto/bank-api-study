package repository

import (
	"bank-api/internal/models"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/lib/pq"
	"time"
)

var ErrNotFound = errors.New("not found")

type Repo struct {
	DB     *sql.DB
	PGPKey string
}

func New(db *sql.DB, key string) *Repo { return &Repo{db, key} }
func (r *Repo) CreateUser(ctx context.Context, email, user, hash string) (int64, error) {
	var id int64
	err := r.DB.QueryRowContext(ctx, `INSERT INTO users(email,username,password_hash) VALUES($1,$2,$3) RETURNING id`, email, user, hash).Scan(&id)
	if e, ok := err.(*pq.Error); ok && e.Code == "23505" {
		return 0, fmt.Errorf("email or username already exists")
	}
	return id, err
}
func (r *Repo) GetUserByLogin(ctx context.Context, login string) (models.User, error) {
	var u models.User
	err := r.DB.QueryRowContext(ctx, `SELECT id,email,username,password_hash,created_at FROM users WHERE email=$1 OR username=$1`, login).Scan(&u.ID, &u.Email, &u.Username, &u.PasswordHash, &u.CreatedAt)
	if err == sql.ErrNoRows {
		return u, ErrNotFound
	}
	return u, err
}
func (r *Repo) GetUserEmail(ctx context.Context, id int64) (string, error) {
	var s string
	err := r.DB.QueryRowContext(ctx, `SELECT email FROM users WHERE id=$1`, id).Scan(&s)
	return s, err
}
func (r *Repo) CreateAccount(ctx context.Context, uid int64, num string) (models.Account, error) {
	var a models.Account
	err := r.DB.QueryRowContext(ctx, `INSERT INTO accounts(user_id,number) VALUES($1,$2) RETURNING id,user_id,number,balance,currency,created_at`, uid, num).Scan(&a.ID, &a.UserID, &a.Number, &a.Balance, &a.Currency, &a.CreatedAt)
	return a, err
}
func (r *Repo) ListAccounts(ctx context.Context, uid int64) ([]models.Account, error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT id,user_id,number,balance,currency,created_at FROM accounts WHERE user_id=$1 ORDER BY id`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Account
	for rows.Next() {
		var a models.Account
		if err = rows.Scan(&a.ID, &a.UserID, &a.Number, &a.Balance, &a.Currency, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
func (r *Repo) OwnsAccount(ctx context.Context, uid, aid int64) (bool, error) {
	var ok bool
	err := r.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM accounts WHERE id=$1 AND user_id=$2)`, aid, uid).Scan(&ok)
	return ok, err
}
func (r *Repo) Deposit(ctx context.Context, uid, aid int64, amount float64) (float64, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var bal float64
	err = tx.QueryRowContext(ctx, `UPDATE accounts SET balance=balance+$1 WHERE id=$2 AND user_id=$3 RETURNING balance`, amount, aid, uid).Scan(&bal)
	if err == sql.ErrNoRows {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO transactions(user_id,to_account_id,type,amount,description) VALUES($1,$2,'deposit',$3,'Account deposit')`, uid, aid, amount)
	if err != nil {
		return 0, err
	}
	return bal, tx.Commit()
}
func (r *Repo) Transfer(ctx context.Context, uid, from, to int64, amount float64) error {
	tx, err := r.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var owner int64
	var bal float64
	err = tx.QueryRowContext(ctx, `SELECT user_id,balance FROM accounts WHERE id=$1 FOR UPDATE`, from).Scan(&owner, &bal)
	if err != nil {
		return err
	}
	if owner != uid {
		return errors.New("access denied")
	}
	if bal < amount {
		return errors.New("insufficient funds")
	}
	var toOwner int64
	err = tx.QueryRowContext(ctx, `SELECT user_id FROM accounts WHERE id=$1 FOR UPDATE`, to).Scan(&toOwner)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE accounts SET balance=balance-$1 WHERE id=$2`, amount, from); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE accounts SET balance=balance+$1 WHERE id=$2`, amount, to); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO transactions(user_id,from_account_id,to_account_id,type,amount,description) VALUES($1,$2,$3,'transfer',$4,'Account transfer')`, uid, from, to, amount)
	if err != nil {
		return err
	}
	return tx.Commit()
}
func (r *Repo) CreateCard(ctx context.Context, uid, aid int64, num, exp, cvvHash, hmac string) (int64, error) {
	var id int64
	err := r.DB.QueryRowContext(ctx, `INSERT INTO cards(user_id,account_id,number_encrypted,expiry_encrypted,cvv_hash,data_hmac) VALUES($1,$2,pgp_sym_encrypt($3,$7,'cipher-algo=aes256'),pgp_sym_encrypt($4,$7,'cipher-algo=aes256'),$5,$6) RETURNING id`, uid, aid, num, exp, cvvHash, hmac, r.PGPKey).Scan(&id)
	return id, err
}
func (r *Repo) ListCards(ctx context.Context, uid int64) ([]models.Card, error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT id,account_id,pgp_sym_decrypt(number_encrypted,$2),pgp_sym_decrypt(expiry_encrypted,$2),created_at FROM cards WHERE user_id=$1 ORDER BY id`, uid, r.PGPKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Card
	for rows.Next() {
		var c models.Card
		if err = rows.Scan(&c.ID, &c.AccountID, &c.Number, &c.Expiry, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
func (r *Repo) CardPayment(ctx context.Context, uid, cardID int64, amount float64) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var aid int64
	err = tx.QueryRowContext(ctx, `SELECT account_id FROM cards WHERE id=$1 AND user_id=$2`, cardID, uid).Scan(&aid)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `UPDATE accounts SET balance=balance-$1 WHERE id=$2 AND user_id=$3 AND balance >= $1`, amount, aid, uid)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return errors.New("insufficient funds")
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO transactions(user_id,from_account_id,type,amount,description) VALUES($1,$2,'card_payment',$3,'Virtual card payment')`, uid, aid, amount)
	if err != nil {
		return err
	}
	return tx.Commit()
}
func (r *Repo) CreateCredit(ctx context.Context, uid, aid int64, p, rate, payment float64, months int) (int64, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var cid int64
	err = tx.QueryRowContext(ctx, `INSERT INTO credits(user_id,account_id,principal,annual_rate,months,monthly_payment,remaining) VALUES($1,$2,$3,$4,$5,$6,$3) RETURNING id`, uid, aid, p, rate, months, payment).Scan(&cid)
	if err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE accounts SET balance=balance+$1 WHERE id=$2 AND user_id=$3`, p, aid, uid)
	if err != nil {
		return 0, err
	}
	for i := 1; i <= months; i++ {
		due := time.Now().AddDate(0, i, 0)
		if _, err = tx.ExecContext(ctx, `INSERT INTO payment_schedules(credit_id,due_date,amount) VALUES($1,$2,$3)`, cid, due, payment); err != nil {
			return 0, err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO transactions(user_id,to_account_id,type,amount,description) VALUES($1,$2,'credit_disbursement',$3,'Credit issued')`, uid, aid, p)
	if err != nil {
		return 0, err
	}
	return cid, tx.Commit()
}
func (r *Repo) Schedule(ctx context.Context, uid, cid int64) ([]models.Payment, error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT ps.id,ps.credit_id,ps.due_date,ps.amount,ps.status,ps.paid_at FROM payment_schedules ps JOIN credits c ON c.id=ps.credit_id WHERE c.user_id=$1 AND c.id=$2 ORDER BY due_date`, uid, cid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Payment
	for rows.Next() {
		var p models.Payment
		if err = rows.Scan(&p.ID, &p.CreditID, &p.DueDate, &p.Amount, &p.Status, &p.PaidAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
func (r *Repo) Analytics(ctx context.Context, uid int64) (map[string]float64, error) {
	var income float64
	var expense float64
	var creditRemaining float64
	var monthlyCreditPayments float64

	err := r.DB.QueryRowContext(
		ctx,
		`
		SELECT
			COALESCE(SUM(
				CASE
					WHEN type IN ('deposit', 'credit_disbursement')
					THEN amount
					ELSE 0
				END
			), 0),
			COALESCE(SUM(
				CASE
					WHEN type IN (
						'withdrawal',
						'transfer',
						'card_payment',
						'credit_payment',
						'penalty'
					)
					THEN amount
					ELSE 0
				END
			), 0)
		FROM transactions
		WHERE user_id = $1
		  AND created_at >= date_trunc('month', now())
		`,
		uid,
	).Scan(&income, &expense)
	if err != nil {
		return nil, err
	}

	err = r.DB.QueryRowContext(
		ctx,
		`
		SELECT
			COALESCE(SUM(remaining), 0),
			COALESCE(SUM(monthly_payment), 0)
		FROM credits
		WHERE user_id = $1
		  AND status = 'active'
		`,
		uid,
	).Scan(&creditRemaining, &monthlyCreditPayments)
	if err != nil {
		return nil, err
	}

	result := map[string]float64{
		"income":                  income,
		"expense":                 expense,
		"credit_remaining":        creditRemaining,
		"monthly_credit_payments": monthlyCreditPayments,
	}

	return result, nil
}
func (r *Repo) Predict(ctx context.Context, uid, aid int64, days int) (float64, error) {
	var bal, scheduled float64
	err := r.DB.QueryRowContext(ctx, `SELECT balance FROM accounts WHERE id=$1 AND user_id=$2`, aid, uid).Scan(&bal)
	if err != nil {
		return 0, err
	}
	err = r.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(ps.amount),0) FROM payment_schedules ps JOIN credits c ON c.id=ps.credit_id WHERE c.account_id=$1 AND c.user_id=$2 AND ps.status='pending' AND ps.due_date<=current_date+$3`, aid, uid, days).Scan(&scheduled)
	return bal - scheduled, err
}
func (r *Repo) ProcessDue(ctx context.Context) error {
	rows, err := r.DB.QueryContext(ctx, `SELECT ps.id,c.id,c.user_id,c.account_id,ps.amount FROM payment_schedules ps JOIN credits c ON c.id=ps.credit_id WHERE ps.status='pending' AND ps.due_date<=current_date AND c.status='active'`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type x struct {
		pid, cid, uid, aid int64
		amt                float64
	}
	var xs []x
	for rows.Next() {
		var v x
		if err = rows.Scan(&v.pid, &v.cid, &v.uid, &v.aid, &v.amt); err != nil {
			return err
		}
		xs = append(xs, v)
	}
	for _, v := range xs {
		tx, e := r.DB.BeginTx(ctx, nil)
		if e != nil {
			return e
		}
		res, e := tx.ExecContext(ctx, `UPDATE accounts SET balance=balance-$1 WHERE id=$2 AND balance >= $1`, v.amt, v.aid)
		if e != nil {
			tx.Rollback()
			continue
		}
		n, _ := res.RowsAffected()
		if n == 1 {
			tx.ExecContext(ctx, `UPDATE payment_schedules SET status='paid',paid_at=now() WHERE id=$1`, v.pid)
			tx.ExecContext(ctx, `UPDATE credits SET remaining=GREATEST(remaining-$1,0),status=CASE WHEN remaining-$1<=0 THEN 'closed' ELSE status END WHERE id=$2`, v.amt, v.cid)
			tx.ExecContext(ctx, `INSERT INTO transactions(user_id,from_account_id,type,amount,description) VALUES($1,$2,'credit_payment',$3,'Automatic credit payment')`, v.uid, v.aid, v.amt)
		} else {
			pen := v.amt * 0.10
			tx.ExecContext(ctx, `UPDATE payment_schedules SET amount=amount+$1,status='overdue' WHERE id=$2`, pen, v.pid)
			tx.ExecContext(ctx, `UPDATE credits SET remaining=remaining+$1 WHERE id=$2`, pen, v.cid)
			tx.ExecContext(ctx, `INSERT INTO transactions(user_id,from_account_id,type,amount,description) VALUES($1,$2,'penalty',$3,'10% overdue penalty')`, v.uid, v.aid, pen)
		}
		tx.Commit()
	}
	return nil
}
