package service

import (
	"bank-api/internal/config"
	"bank-api/internal/models"
	"bank-api/internal/repository"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/beevik/etree"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	gomail "gopkg.in/gomail.v2"
	"io"
	"math"
	mrand "math/rand"
	"net/http"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Service struct {
	R *repository.Repo
	C *config.Config
}

func New(r *repository.Repo, c *config.Config) *Service { return &Service{r, c} }

var userRe = regexp.MustCompile(`^[a-zA-Z0-9_]{3,32}$`)

func (s *Service) Register(ctx context.Context, email, user, pass string) (int64, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if _, e := mail.ParseAddress(email); e != nil {
		return 0, errors.New("invalid email")
	}
	if !userRe.MatchString(user) {
		return 0, errors.New("username must be 3-32 chars: letters, digits, underscore")
	}
	if len(pass) < 8 {
		return 0, errors.New("password must contain at least 8 characters")
	}
	h, e := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
	if e != nil {
		return 0, e
	}
	return s.R.CreateUser(ctx, email, user, string(h))
}
func (s *Service) Login(ctx context.Context, login, pass string) (string, error) {
	u, e := s.R.GetUserByLogin(ctx, login)
	if e != nil {
		return "", errors.New("invalid credentials")
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(pass)) != nil {
		return "", errors.New("invalid credentials")
	}
	cl := jwt.RegisteredClaims{Subject: strconv.FormatInt(u.ID, 10), IssuedAt: jwt.NewNumericDate(time.Now()), ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour))}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, cl).SignedString([]byte(s.C.JWTSecret))
}
func accountNumber() string {
	b := make([]byte, 8)
	rand.Read(b)
	return fmt.Sprintf("40817%015d", new(bigInt).set(b)%1000000000000000)
}

type bigInt struct{ v uint64 }

func (b *bigInt) set(x []byte) uint64 {
	for _, c := range x {
		b.v = b.v<<8 | uint64(c)
	}
	return b.v
}
func (s *Service) CreateAccount(ctx context.Context, uid int64) (models.Account, error) {
	return s.R.CreateAccount(ctx, uid, accountNumber())
}
func (s *Service) Deposit(ctx context.Context, uid, aid int64, a float64) (float64, error) {
	if a <= 0 {
		return 0, errors.New("amount must be positive")
	}
	return s.R.Deposit(ctx, uid, aid, round(a))
}
func (s *Service) Transfer(ctx context.Context, uid, f, t int64, a float64) error {
	if f == t || a <= 0 {
		return errors.New("invalid transfer")
	}
	return s.R.Transfer(ctx, uid, f, t, round(a))
}
func luhn(base string) string {
	sum := 0
	parity := (len(base) + 1) % 2
	for i, c := range base {
		d := int(c - '0')
		if i%2 == parity {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	return base + strconv.Itoa((10-sum%10)%10)
}
func genCard() (string, string, string) {
	base := "2200"
	for len(base) < 15 {
		base += strconv.Itoa(mrand.Intn(10))
	}
	num := luhn(base)
	exp := time.Now().AddDate(3, 0, 0).Format("01/06")
	cvv := fmt.Sprintf("%03d", mrand.Intn(1000))
	return num, exp, cvv
}
func (s *Service) CreateCard(ctx context.Context, uid, aid int64) (models.Card, string, error) {
	ok, e := s.R.OwnsAccount(ctx, uid, aid)
	if e != nil || !ok {
		return models.Card{}, "", errors.New("account not found")
	}
	num, exp, cvv := genCard()
	h, _ := bcrypt.GenerateFromPassword([]byte(cvv), bcrypt.DefaultCost)
	mac := hmac.New(sha256.New, []byte(s.C.CardHMACSecret))
	mac.Write([]byte(num + "|" + exp))
	sig := hex.EncodeToString(mac.Sum(nil))
	id, e := s.R.CreateCard(ctx, uid, aid, num, exp, string(h), sig)
	return models.Card{ID: id, AccountID: aid, Number: num, Expiry: exp, CreatedAt: time.Now()}, cvv, e
}
func (s *Service) CreateCredit(ctx context.Context, uid, aid int64, p float64, months int) (map[string]any, error) {
	if p <= 0 || months < 1 || months > 360 {
		return nil, errors.New("invalid credit parameters")
	}
	ok, e := s.R.OwnsAccount(ctx, uid, aid)
	if e != nil || !ok {
		return nil, errors.New("account not found")
	}
	rate, e := s.CBRRate(ctx)
	if e != nil {
		rate = 20
	}
	r := rate / 100 / 12
	payment := p * r * math.Pow(1+r, float64(months)) / (math.Pow(1+r, float64(months)) - 1)
	payment = round(payment)
	id, e := s.R.CreateCredit(ctx, uid, aid, round(p), rate, payment, months)
	return map[string]any{"credit_id": id, "annual_rate": rate, "monthly_payment": payment}, e
}
func (s *Service) CBRRate(ctx context.Context) (float64, error) {
	from := time.Now().AddDate(0, 0, -30).Format("2006-01-02")
	to := time.Now().Format("2006-01-02")
	body := fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?><soap12:Envelope xmlns:soap12="http://www.w3.org/2003/05/soap-envelope"><soap12:Body><KeyRate xmlns="http://web.cbr.ru/"><fromDate>%s</fromDate><ToDate>%s</ToDate></KeyRate></soap12:Body></soap12:Envelope>`, from, to)
	req, _ := http.NewRequestWithContext(ctx, "POST", "https://www.cbr.ru/DailyInfoWebServ/DailyInfo.asmx", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/soap+xml; charset=utf-8")
	client := &http.Client{Timeout: 10 * time.Second}
	resp, e := client.Do(req)
	if e != nil {
		return 0, e
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	doc := etree.NewDocument()
	if e = doc.ReadFromBytes(raw); e != nil {
		return 0, e
	}
	els := doc.FindElements("//*[local-name()='KR']")
	if len(els) == 0 {
		return 0, errors.New("key rate not found")
	}
	latest := els[len(els)-1]
	re := latest.FindElement("./*[local-name()='Rate']")
	if re == nil {
		return 0, errors.New("Rate missing")
	}
	v, e := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(re.Text()), ",", "."), 64)
	return v + 5, e
}
func (s *Service) SendEmail(to, subject, html string) error {
	if !s.C.SMTPEnabled {
		return nil
	}
	m := gomail.NewMessage()
	m.SetHeader("From", s.C.SMTPFrom)
	m.SetHeader("To", to)
	m.SetHeader("Subject", subject)
	m.SetBody("text/html", html)
	d := gomail.NewDialer(s.C.SMTPHost, s.C.SMTPPort, s.C.SMTPUser, s.C.SMTPPass)
	d.TLSConfig = &tls.Config{ServerName: s.C.SMTPHost, MinVersion: tls.VersionTLS12}
	return d.DialAndSend(m)
}
func round(v float64) float64 { return math.Round(v*100) / 100 }
